package lan

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo/audio"
	"io"
	"math"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type State int32

const (
	Connecting State = iota
	AwaitingApproval
	Idle
	Receiving
	Reconnecting
	Disconnected
)

type Receiver struct {
	pin     string
	channel atomic.Int32
	state   atomic.Int32
	paused  atomic.Bool

	rendered       atomic.Int64
	cancel         context.CancelFunc
	status         atomic.Value
	volume         atomic.Int32
	delay          atomic.Int32
	autoTrim       atomic.Int32
	autoActive     atomic.Bool
	autoExpires    atomic.Int64
	hostChannel    atomic.Int32
	hostChannelSet atomic.Bool
	calMu          sync.Mutex
	calHello       *CalHello
	reconnectStore ReconnectStore
	done           chan struct{}
}

// JoinOptions configures identity and optional reconnect token persistence
// before the receiver starts its network goroutine (avoiding startup races).
type JoinOptions struct {
	Identity *CalHello
	Store    ReconnectStore
}

func (r *Receiver) State() State          { return State(r.state.Load()) }
func (r *Receiver) SetPaused(paused bool) { r.paused.Store(paused) }
func (r *Receiver) Paused() bool          { return r.paused.Load() }
func (r *Receiver) setStatus(state State, text string) {
	r.status.Store(text)
	r.state.Store(int32(state))
}
func (r *Receiver) Status() string { status, _ := r.status.Load().(string); return status }
func (r *Receiver) Volume(n int)   { r.volume.Store(int32(max(0, min(100, n)))) }
func (r *Receiver) Delay(ms int)   { r.delay.Store(int32(ms)) }
func (r *Receiver) Close()         { r.cancel() }
func (r *Receiver) Ended() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}
func Join(ip string) (*Receiver, error) {
	return JoinWithOptions(ip, JoinOptions{})
}

func JoinWithOptions(ip string, opts JoinOptions) (*Receiver, error) {
	ip, pin, _ := strings.Cut(strings.TrimSpace(ip), "#")
	ip = strings.TrimSpace(ip)
	pin = strings.ToLower(strings.TrimSpace(pin))
	if _, err := hex.DecodeString(pin); err != nil || len(pin) != 24 {
		return nil, errors.New("Gunakan IP#sidik-jari dari host")
	}
	if len(ip) >= 8 && strings.EqualFold(ip[:8], "https://") {
		ip = ip[8:]
	}
	ip = strings.TrimSuffix(strings.TrimSuffix(ip, "/"), ":4318")
	addr, e := netip.ParseAddr(ip)
	if e != nil || !addr.Is4() || (!addr.IsPrivate() && ip != "127.0.0.1") {
		return nil, errors.New("Masukkan IP privat host")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Receiver{
		pin:            pin,
		cancel:         cancel,
		done:           make(chan struct{}),
		reconnectStore: opts.Store,
	}
	if opts.Identity != nil {
		id := *opts.Identity
		id.ID = strings.TrimSpace(id.ID)
		id.Name = strings.TrimSpace(id.Name)
		id.RouteID = strings.TrimSpace(id.RouteID)
		id.SupportsTrim = true
		r.calHello = &id
	}
	r.setStatus(Connecting, "Menghubungkan…")
	r.Volume(50)
	go r.listen(ctx, "https://"+ip+":4318")
	return r, nil
}

type timeline struct {
	localMonitor    bool
	live            bool
	mu              sync.Mutex
	rate, channels  int
	queue           []Packet
	receiver        *Receiver
	clock           int64
	next            int64
	decoded, origin int64
	locked          bool
	scratch         []float32
}

func (t *timeline) SampleRate() int         { return t.rate }
func (t *timeline) Channels() int           { return t.channels }
func (t *timeline) Len() int64              { return -1 }
func (t *timeline) SetPosition(int64) error { return nil }
func (t *timeline) Read(buf []float32) (int, error) {
	// MyGo decodes on a worker which normally prefetches a full second.
	// Cap lookahead before taking the queue lock so future packets can arrive.
	buf = buf[:min(len(buf), t.channels*(t.rate/100))]
	t.mu.Lock()
	now := (time.Now().UnixMilli() + t.clock + 40) * int64(t.rate) / 1000
	ahead := t.next - now
	limit := int64(t.rate / 12)
	if t.live {
		limit = int64(t.rate / 40)
	}
	if ahead > limit && ahead < int64(t.rate/2) {
		t.mu.Unlock()
		time.Sleep(time.Duration(ahead-limit) * time.Second / time.Duration(t.rate))
		t.mu.Lock()
		now = (time.Now().UnixMilli() + t.clock + 40) * int64(t.rate) / 1000
	}
	defer t.mu.Unlock()
	if d := now - t.next; d > int64(t.rate/25) || d < -int64(t.rate/2) {
		t.next = now
	}
	out := buf
	frames := t.advance(len(out) / t.channels)
	if frames*t.channels != len(out) {
		n := frames * t.channels
		if cap(t.scratch) < n {
			t.scratch = make([]float32, n+64)
		}
		buf = t.scratch[:n]
	}
	clear(buf)
	delay := int64(t.receiver.EffectiveDelay())
	if t.live {
		minDelay := int64(-10)
		if t.localMonitor {
			// SharedLead reserves 160 ms. Leave 80 ms for decoder
			// lookahead, one capture block and scheduling jitter.
			minDelay = -80
		}
		delay = max(minDelay, min(350, delay))
	}
	at := t.next - delay*int64(t.rate)/1000
	if t.live && delay < 0 && len(t.queue) > 0 {
		last := t.queue[len(t.queue)-1]
		end := last.At*int64(t.rate)/1000 + int64(len(last.PCM)/(2*t.channels))
		at = min(at, max(t.next, end-int64(frames)))
	}
	gain := float32(t.receiver.volume.Load()) / 3276800
	if t.receiver.Paused() {
		gain = 0
	}

	t.next += int64(frames)
	for len(t.queue) > 0 {
		p := t.queue[0]
		offset := int(p.At*int64(t.rate)/1000 - at)
		if offset >= frames {
			break
		}
		count := len(p.PCM) / 2 / t.channels
		for i := max(0, -offset) * t.channels; i < min(count, frames-offset)*t.channels; i++ {
			buf[offset*t.channels+i] = float32(int16(binary.LittleEndian.Uint16(p.PCM[2*i:]))) * gain
		}
		if n := min(count, frames-offset) - max(0, -offset); n > 0 {
			t.receiver.rendered.Add(int64(n))
		}
		if offset+count > frames {
			break
		}
		t.queue[0] = Packet{}
		t.queue = t.queue[1:]
	}
	if ch := t.receiver.channel.Load(); t.channels == 2 && ch != 0 && !t.receiver.hostChannelSet.Load() {
		for i := 0; i < len(buf); i += 2 {
			v := (buf[i] + buf[i+1]) / 2
			if ch == 1 || ch == 2 {
				v = buf[i+int(ch)-1]
			}
			buf[i], buf[i+1] = v, v
		}
	}
	if len(out) != len(buf) {
		interpolate(out, buf, t.channels)
	}
	return len(out), nil
}
func (r *Receiver) listen(ctx context.Context, url string) {
	defer close(r.done)
	defer r.state.Store(int32(Disconnected))
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil, TLSClientConfig: pinned(r.pin)}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	var key string
	var savedTok string
	if r.reconnectStore != nil {
		tok, expMS := r.reconnectStore.Load(r.pin)
		if len(tok) == reconnectTokenLen && (expMS == 0 || time.Now().UnixMilli() < expMS) {
			savedTok = tok
		} else if tok != "" {
			r.reconnectStore.Clear(r.pin)
		}
	}
	request := func(ctx context.Context, path string, v any) (int, error) {
		req, _ := http.NewRequestWithContext(ctx, "POST", url+path, nil)
		req.Header.Set("X-Soryvu", "1")
		req.Header.Set("X-Session", key)
		if path == "/join" && savedTok != "" {
			req.Header.Set("X-Reconnect-Token", savedTok)
		}
		res, e := client.Do(req)
		if e != nil {
			return 0, e
		}
		defer res.Body.Close()
		if res.StatusCode == 200 && v != nil {
			return 200, json.NewDecoder(io.LimitReader(res.Body, 160000)).Decode(v)
		}
		return res.StatusCode, nil
	}
	var j struct {
		Key, Code string
		Approved  bool
	}
	if code, e := request(ctx, "/join", &j); code != 200 || e != nil || len(j.Key) != 48 || len(j.Code) != 8 {
		r.setStatus(Disconnected, "Periksa alamat dan sidik jari TLS")
		return
	}
	if savedTok != "" && !j.Approved && r.reconnectStore != nil {
		r.reconnectStore.Clear(r.pin)
	}
	key = j.Key
	defer func() {
		leaveCtx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		request(leaveCtx, "/leave", nil)
	}()
	r.sendCalHello(ctx, client, url, key)
	tokenFetched := j.Approved
	if !j.Approved {
		r.setStatus(AwaitingApproval, "Cocokkan kode "+j.Code+" di host")
	}
	var player playback
	reset := player.close
	defer reset()
	epoch, seq := 0, 0
	var clock clockFilter
	var lostSince time.Time
	wait := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		var f Packet
		start := time.Now()
		code, err := request(ctx, fmt.Sprintf("/frame?epoch=%d&after=%d&push=1", epoch, seq), &f)
		if code == 403 {
			if r.reconnectStore != nil {
				r.reconnectStore.Clear(r.pin)
			}
			r.setStatus(Disconnected, "Ditolak atau sesi berakhir")
			return
		}
		if code == 202 {
			lostSince = time.Time{}
			wait = 450 * time.Millisecond
			continue
		}
		if !tokenFetched && code == 200 && err == nil {
			tokenFetched = true
			r.fetchReconnectToken(ctx, client, url, key)
		}
		if err != nil || code != 200 {
			if err != nil {
				msg := err.Error()
				if strings.Contains(msg, "sidik jari TLS salah") || strings.Contains(msg, "sertifikat kedaluwarsa") {
					r.setStatus(Disconnected, "Host dimulai ulang atau sertifikat berubah. Sambungkan ulang.")
					return
				}
			}
			if lostSince.IsZero() {
				lostSince = time.Now()
			}
			if time.Since(lostSince) >= 12*time.Second {
				r.setStatus(Disconnected, "Host terputus atau mati.")
				return
			}
			r.setStatus(Reconnecting, "Menyambung ulang…")
			reset()
			clock = clockFilter{}
			seq = 0
			wait = 600 * time.Millisecond
			continue
		}
		lostSince = time.Time{}
		r.applyCalCommand(f.Cal)
		if f.HostLag < -350 || f.HostLag > 350 || f.Now <= 0 || f.Now > 1e13 {
			r.setStatus(Disconnected, "Waktu host tidak valid")
			return
		}
		shift := clock.observe(f.Now, start.UnixMilli(), float64(time.Since(start).Microseconds())/1000)
		if f.Epoch != epoch {
			reset()
			seq = 0
			epoch = f.Epoch
		}
		wait = 22 * time.Millisecond
		if f.Mode == "idle" {
			r.setStatus(Idle, "Terhubung · Menunggu audio")
			wait = 150 * time.Millisecond
			continue
		}
		if f.Mode == "live" {
			r.setStatus(Receiving, "Terhubung · Audio sistem")
			r.stream(ctx, url, key, epoch, &clock, &player, client)
			reset()
			wait = 25 * time.Millisecond
			continue
		}
		if len(f.PCM) == 0 {
			continue
		}
		if f.Rate < 8000 || f.Rate > 192000 || f.Channels < 1 || f.Channels > 2 || len(f.PCM)%(2*f.Channels) != 0 || f.Seq <= seq || f.At-f.Now > 1200 || f.At-f.Now < -200 || f.Now < 0 || f.Now > 1e13 {
			r.setStatus(Disconnected, "Format audio tidak valid")
			return
		}
		player.feed(r, f, shift)
		if audio.Err() != nil {
			r.setStatus(Receiving, "Periksa keluaran audio")
		} else {
			r.setStatus(Receiving, "Terhubung · Streaming")
		}
		seq = f.Seq
		wait = 0
	}
}

// directLiveOffset aligns native and browser receivers on a single shared
// presentation target for the direct ("Siarkan sistem") path without letting
// each speaker drift independently via per-device adaptive buffering.
const directLiveOffset = int64(55)

func livePacketTarget(at int64, direct bool) int64 {
	if direct {
		return at + directLiveOffset
	}
	return at
}

func (r *Receiver) warmupClock(ctx context.Context, url, key string, epoch int, clock *clockFilter, client *http.Client) {
	for i := 0; i < 5; i++ {
		if ctx.Err() != nil {
			return
		}
		req, err := http.NewRequestWithContext(ctx, "POST", url+"/frame?push=1", nil)
		if err != nil {
			return
		}
		req.Header.Set("X-Soryvu", "1")
		req.Header.Set("X-Session", key)
		start := time.Now()
		res, err := client.Do(req)
		if err != nil {
			return
		}
		var f Packet
		decErr := json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&f)
		status := res.StatusCode
		res.Body.Close()
		if status != http.StatusOK || decErr != nil || f.Epoch != epoch || f.Mode != "live" {
			return
		}
		clock.observe(f.Now, start.UnixMilli(), float64(time.Since(start).Microseconds())/1000)
		if i < 4 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(25 * time.Millisecond):
			}
		}
	}
}

func (r *Receiver) stream(parent context.Context, url, key string, epoch int, clock *clockFilter, player *playback, client *http.Client) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	// Collect multiple low-RTT clock samples before scheduling live audio so a
	// single Wi-Fi spike on startup cannot lock two speakers tens of ms apart.
	r.warmupClock(ctx, url, key, epoch, clock, client)
	frames := make(chan Packet, 4)
	go func() {
		defer close(frames)
		c := *client
		c.Timeout = 0
		req, _ := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/stream?epoch=%d", url, epoch), nil)
		req.Header.Set("X-Soryvu", "1")
		req.Header.Set("X-Session", key)
		res, e := c.Do(req)
		if e != nil {
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return
		}
		for {
			// Keep b allocated inside the loop so each frame owns a distinct slice.
			var b [recordSize]byte
			if _, e := io.ReadFull(res.Body, b[:]); e != nil {
				return
			}
			direct := b[12] == 0
			at := livePacketTarget(int64(binary.LittleEndian.Uint64(b[4:])), direct)
			p := Packet{Seq: int(binary.LittleEndian.Uint32(b[:])), Epoch: epoch, Mode: "live", Direct: direct, At: at, Rate: 48000, Channels: 2, PCM: b[16:]}
			select {
			case frames <- p:
			case <-ctx.Done():
				return
			}
		}
	}()
	var clockShift atomic.Int64
	clockShift.Store(int64(math.Round(clock.offset)))
	var lastData atomic.Int64
	lastData.Store(time.Now().UnixMilli())
	hbDone := make(chan struct{})
	go func() {
		defer close(hbDone)
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				req, err := http.NewRequestWithContext(ctx, "POST", url+"/frame?push=1", nil)
				if err != nil {
					cancel()
					return
				}
				req.Header.Set("X-Soryvu", "1")
				req.Header.Set("X-Session", key)
				start := time.Now()
				res, e := client.Do(req)
				if e != nil {
					cancel()
					return
				}
				if res.StatusCode == http.StatusForbidden {
					res.Body.Close()
					r.setStatus(Disconnected, "Ditolak atau sesi berakhir")
					cancel()
					return
				}
				if res.StatusCode != http.StatusOK {
					res.Body.Close()
					r.setStatus(Reconnecting, "Menyambung ulang audio")
					cancel()
					return
				}
				var f Packet
				e = json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&f)
				res.Body.Close()
				if e != nil || f.Epoch != epoch || f.Mode != "live" || (f.Seq > 0 && time.Since(time.UnixMilli(lastData.Load())) > 2*time.Second) {
					r.setStatus(Reconnecting, "Menyambung ulang audio")
					cancel()
					return
				}
				r.applyCalCommand(f.Cal)
				clockShift.Store(clock.observe(f.Now, start.UnixMilli(), float64(time.Since(start).Microseconds())/1000))
			}
		}
	}()
	defer func() {
		cancel()
		<-hbDone
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case p, ok := <-frames:
			if !ok {
				return
			}
			shift := clockShift.Load()
			if d := p.At - time.Now().UnixMilli() - shift; d < -10 || d > 500 {
				continue
			}
			lastData.Store(time.Now().UnixMilli())
			player.feed(r, p, shift)
		}
	}
}

var Channels = []string{"Stereo", "Kiri", "Kanan", "Mono"}

func (r *Receiver) Channel(index int) { r.channel.Store(int32(index & 3)) }
