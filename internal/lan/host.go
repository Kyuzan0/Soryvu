package lan

import (
	"crypto/rand"
	"crypto/tls"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed receiver.html
var page []byte

const Port = 4318
const Lead = 800 * time.Millisecond
const Block = 80 * time.Millisecond
const TrustTTL = 24 * time.Hour
const maxTrusted = 32
const minInstallIDLen = 16

type trustedPeer struct {
	name      string
	routeID   string
	channel   int
	expiresAt time.Time
}

type Peer struct {
	Code, IP     string
	InstallID    string
	Name         string
	RouteID      string
	CanCalibrate bool
	Channel      int
	cal          *CalCommand
	seen         time.Time
	allowed      bool
}
type Packet struct {
	Direct         bool        `json:"-"`
	Target         string      `json:"-"`
	Cal            *CalCommand `json:"cal,omitempty"`
	Now            int64
	HostLag        int64
	Epoch          int
	Mode           string
	Seq            int
	At             int64
	Rate, Channels int
	PCM            []byte
}
type Host struct {
	beacon         *net.UDPConn
	beaconTimer    *time.Timer
	beaconStop     chan struct{}
	lastSignal     time.Time
	mu             sync.Mutex
	server         *http.Server
	URL, Pin       string
	peers          map[string]*Peer
	trusted        map[string]trustedPeer
	epoch          int
	mode           string
	pcm            []byte
	rate, channels int
	start          time.Time
	offset, lag    time.Duration
	ring           []Packet
	seq            int
	wake           chan struct{}
	shared         bool
	localChannel   int
	cal            *calState
	pingQueue      []calBlock
}

func Addresses() []string {
	var result []string
	ips, _ := net.InterfaceAddrs()
	for _, ip := range ips {
		p, e := netip.ParsePrefix(ip.String())
		if e == nil && p.Addr().Is4() && p.Addr().IsPrivate() {
			result = append(result, p.Addr().String())
		}
	}
	sort.Strings(result)
	// Prefer the address selected by the local route table. No packet is sent.
	if c, e := net.Dial("udp4", "192.0.2.1:9"); e == nil {
		defer c.Close()
		route := c.LocalAddr().(*net.UDPAddr).IP
		if len(result) == 0 && route.IsPrivate() {
			return []string{route.String()}
		}
		for i, ip := range result {
			if ip == c.LocalAddr().(*net.UDPAddr).IP.String() {
				result[i], result[0] = result[0], result[i]
			}
		}
	}
	return result
}
func Listen(ip string) (*Host, error) {
	a, e := netip.ParseAddr(ip)
	if e != nil || !a.Is4() || (!a.IsPrivate() && ip != "127.0.0.1") {
		return nil, errors.New("pilih alamat IPv4 LAN privat")
	}
	l, e := net.Listen("tcp4", net.JoinHostPort(ip, strconv.Itoa(Port)))
	if e != nil {
		return nil, e
	}
	cfg, pin, e := identity(ip)
	if e != nil {
		l.Close()
		return nil, e
	}
	h := New()
	h.Pin = pin
	h.URL = "https://" + l.Addr().String()
	h.server = &http.Server{Handler: h, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 4 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
	go h.server.Serve(tls.NewListener(l, cfg))
	return h, nil
}
func New() *Host {
	return &Host{
		peers:   make(map[string]*Peer),
		trusted: make(map[string]trustedPeer),
		mode:    "idle",
		epoch:   1,
	}
}
func (h *Host) Close() {
	h.Hide()
	if h.server != nil {
		h.server.Close()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	clear(h.peers)
	clear(h.trusted)
	h.reset("idle")
}
func (h *Host) notify() {
	if h.wake != nil {
		close(h.wake)
	}
	h.wake = make(chan struct{})
}
func (h *Host) reset(mode string) {
	h.epoch++
	h.mode = mode
	h.pcm = nil
	h.ring = nil
	h.seq = 0
	h.shared = false
	h.pingQueue = nil
	h.lastSignal = time.Time{}
	h.notify()
}
func (h *Host) Idle() { h.mu.Lock(); defer h.mu.Unlock(); h.reset("idle") }
func (h *Host) Live() { h.beginLive(false) }
func (h *Host) beginLive(shared bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reset("live")
	h.shared = shared
}

const LiveBlock = 10 * time.Millisecond
const LiveBytes = 480 * 2 * 2
const DirectLead = 55 * time.Millisecond
const SharedLead = 160 * time.Millisecond

func (h *Host) Push(pcm []byte, end time.Time) Packet {
	return h.pushPCM(pcm, end, "")
}

func (h *Host) pushPCM(pcm []byte, end time.Time, target string) Packet {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mode != "live" || len(pcm) != LiveBytes {
		return Packet{}
	}
	for i := 0; i < len(pcm); i += 2 {
		sample := int16(binary.LittleEndian.Uint16(pcm[i:]))
		if sample > 24 || sample < -24 {
			h.lastSignal = end
			break
		}
	}
	lead := DirectLead
	if h.shared {
		lead = SharedLead
	}
	at := end.Add(lead - LiveBlock).UnixMilli()
	if n := len(h.ring); n > 0 {
		targetAt := h.ring[n-1].At + LiveBlock.Milliseconds()
		if abs64(at-targetAt) <= 25 {
			at = targetAt
		} else {
			h.epoch++
			h.ring = nil
			h.seq = 0
		}
	}
	h.seq++
	p := Packet{Seq: h.seq, Epoch: h.epoch, At: at, Rate: 48000, Channels: 2, Target: target, PCM: append([]byte(nil), pcm...)}
	h.ring = append(h.ring, p)
	if len(h.ring) > 24 {
		h.ring[0] = Packet{}
		h.ring = h.ring[1:]
	}
	h.notify()
	return p
}
func (h *Host) File(pcm []byte, rate, channels int, start time.Time, offset time.Duration) {
	if rate <= 0 || (channels != 1 && channels != 2) {
		return
	}
	if offset < 0 {
		offset = 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reset("file")
	frame := max(0, min(int(offset.Seconds()*float64(rate)), len(pcm)/(2*channels)))
	h.pcm = pcm[frame*channels*2:]
	h.rate = rate
	h.channels = channels
	h.start = start
	h.offset = offset
	h.lag = 0
}
func (h *Host) frame(now time.Time, epoch, after int) Packet {
	p := Packet{Mode: h.mode, Epoch: h.epoch, Now: now.UnixMilli()}
	if epoch != h.epoch {
		after = 0
	}
	if h.mode == "live" {
		for _, f := range h.ring {
			if f.Seq > after && f.At+LiveBlock.Milliseconds() > p.Now {
				p.Seq, p.At, p.Rate, p.Channels, p.PCM = f.Seq, f.At, f.Rate, f.Channels, f.PCM
				break
			}
		}
	} else if h.mode == "file" {
		p.HostLag = h.lag.Milliseconds()
		idx := max(0, int((now.Sub(h.start)-h.lag)/Block), after)
		at := h.start.Add(time.Duration(idx) * Block)
		if at.After(now.Add(Lead)) {
			return p
		}
		frame := func(n int) int { return min(len(h.pcm), int(int64(n)*int64(h.rate)*80/1000)*2*h.channels) }
		lo, hi := frame(idx), frame(idx+1)
		if hi > lo {
			p.Seq = idx + 1
			p.At = at.UnixMilli()
			p.Rate = h.rate
			p.Channels = h.channels
			p.PCM = h.pcm[lo:hi]
		}
	}
	return p
}
func (h *Host) cleanupTrusted(now time.Time) {
	for id, tp := range h.trusted {
		if !now.Before(tp.expiresAt) {
			delete(h.trusted, id)
		}
	}
}
func (h *Host) rememberTrustedLocked(p *Peer, now time.Time) {
	if p == nil || !p.allowed || len(p.InstallID) < minInstallIDLen {
		return
	}
	if h.trusted == nil {
		h.trusted = make(map[string]trustedPeer)
	}
	h.cleanupTrusted(now)
	if _, exists := h.trusted[p.InstallID]; !exists && len(h.trusted) >= maxTrusted {
		var oldestID string
		var oldestExp time.Time
		for id, tp := range h.trusted {
			if oldestID == "" || tp.expiresAt.Before(oldestExp) {
				oldestID = id
				oldestExp = tp.expiresAt
			}
		}
		if oldestID != "" {
			delete(h.trusted, oldestID)
		}
	}
	tp := trustedPeer{
		name:      p.Name,
		routeID:   p.RouteID,
		channel:   p.Channel & 3,
		expiresAt: now.Add(TrustTTL),
	}
	if prev, ok := h.trusted[p.InstallID]; ok && tp.name == "" {
		tp.name = prev.name
		if tp.routeID == "" {
			tp.routeID = prev.routeID
		}
	}
	h.trusted[p.InstallID] = tp
}
func (h *Host) cleanup(now time.Time) {
	for key, p := range h.peers {
		if now.Sub(p.seen) > 12*time.Second {
			if p.allowed {
				h.rememberTrustedLocked(p, p.seen)
			}
			delete(h.peers, key)
		}
	}
	h.cleanupTrusted(now)
}
func (h *Host) Peers() (pending Peer, active int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cleanup(time.Now())
	for _, p := range h.peers {
		if p.allowed {
			active++
		} else if pending.Code == "" || p.Code < pending.Code {
			pending = *p
		}
	}
	return
}
func (h *Host) Decide(code string, allow bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, p := range h.peers {
		if p.Code == code && !p.allowed {
			if allow {
				p.allowed = true
				h.rememberTrustedLocked(p, time.Now())
			} else {
				delete(h.peers, k)
			}
			return
		}
	}
}
func token(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }
func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	if h.URL != "" && (r.TLS == nil || "https://"+r.Host != h.URL) {
		w.WriteHeader(403)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	}
	if r.Method != "POST" || r.Header.Get("X-Soryvu") != "1" {
		w.WriteHeader(403)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	now := time.Now()
	h.mu.Lock()
	h.cleanup(now)
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/join" {
		installID := strings.TrimSpace(r.Header.Get("X-Device-Id"))
		if len(installID) < minInstallIDLen || len(installID) > 64 {
			installID = ""
		}
		var tp trustedPeer
		autoApproved := false
		if installID != "" && h.trusted != nil {
			tp, autoApproved = h.trusted[installID]
		}
		if autoApproved {
			for k, p := range h.peers {
				if p.allowed && p.InstallID == installID {
					delete(h.peers, k)
				}
			}
		} else {
			pendingPerIP := 0
			for _, p := range h.peers {
				if !p.allowed && p.IP == ip {
					pendingPerIP++
				}
			}
			if pendingPerIP >= 2 {
				h.mu.Unlock()
				w.WriteHeader(429)
				return
			}
		}
		if len(h.peers) >= 16 {
			h.mu.Unlock()
			w.WriteHeader(429)
			return
		}
		key, code := token(24), token(4)
		peer := &Peer{
			Code:      code,
			IP:        ip,
			InstallID: installID,
			seen:      now,
			allowed:   autoApproved,
		}
		if autoApproved {
			peer.Name = tp.name
			peer.RouteID = tp.routeID
			peer.Channel = tp.channel & 3
			h.rememberTrustedLocked(peer, now)
		}
		h.peers[key] = peer
		h.mu.Unlock()
		if autoApproved {
			fmt.Fprintf(w, `{"Key":"%s","Code":"%s","Approved":true}`, key, code)
		} else {
			fmt.Fprintf(w, `{"Key":"%s","Code":"%s"}`, key, code)
		}
		return
	}
	key := r.Header.Get("X-Session")
	peer := h.peers[key]
	if peer == nil || peer.IP != ip {
		h.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	if r.URL.Path == "/leave" {
		if peer.allowed {
			h.rememberTrustedLocked(peer, now)
		}
		delete(h.peers, key)
		h.mu.Unlock()
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/stream" {
		if !peer.allowed {
			h.mu.Unlock()
			w.WriteHeader(403)
			return
		}
		epoch := h.epoch
		h.mu.Unlock()
		h.stream(w, r, key, epoch)
		return
	}
	if r.URL.Path == "/calibrate/hello" {
		h.handleCalHello(w, r, peer)
		return
	}
	if r.URL.Path != "/frame" {
		h.mu.Unlock()
		w.WriteHeader(404)
		return
	}
	peer.seen = now
	if !peer.allowed {
		h.mu.Unlock()
		w.WriteHeader(202)
		return
	}
	q := r.URL.Query()
	epoch, _ := strconv.Atoi(q.Get("epoch"))
	after, _ := strconv.Atoi(q.Get("after"))
	if after < 0 || after > 100000000 {
		h.mu.Unlock()
		w.WriteHeader(400)
		return
	}
	p := h.frame(now, epoch, after)
	p.Cal = peer.cal
	if h.mode == "live" && q.Get("push") == "1" {
		p.PCM = nil
	} else if peer.Channel != ChannelStereo && p.Channels == 2 && len(p.PCM) >= 4 {
		mixed := make([]byte, len(p.PCM))
		applyChannelPCM(mixed, p.PCM, peer.Channel)
		p.PCM = mixed
	}
	h.mu.Unlock()
	json.NewEncoder(w).Encode(p)
}

// Observe the position already heard on the host. Keep the transport clock
// separate so a new measurement cannot introduce gaps between PCM blocks.
func (h *Host) Observe(now time.Time, pos time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mode != "file" || pos <= h.offset || now.Before(h.start) {
		return
	}
	lag := now.Sub(h.start) - (pos - h.offset)
	if lag < -350*time.Millisecond || lag > 350*time.Millisecond {
		return
	}
	h.lag += (lag - h.lag) / 4
}

func (h *Host) HasSignal() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mode == "live" && time.Since(h.lastSignal) < 1300*time.Millisecond
}
