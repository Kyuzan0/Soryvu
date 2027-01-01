package lan

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// CalTargetPC identifies the local desktop monitor in calibration masking.
const CalTargetPC = "PC"

// CalTargetAll delivers a calibration block to every connected output (used for
// warm-up pilot tones and joint post-calibration verification).
const CalTargetAll = "ALL"

var silentPCM [LiveBytes]byte

// CalCommand is optionally piggybacked on /frame JSON responses. Legacy clients
// ignore unknown JSON fields, preserving full backward compatibility.
type CalCommand struct {
	Session   string `json:"session,omitempty"`
	TrimMS    int    `json:"trimMs"`
	ExpiresMS int64  `json:"expiresMs,omitempty"` // 0 = persistent until cleared
	Clear     bool   `json:"clear,omitempty"`
	Channel   *int   `json:"channel,omitempty"` // optional host-enforced channel (0..3)
}

// CalHello reports optional client identity and calibration capability over the
// paired TLS 1.3 session via POST /calibrate/hello.
type CalHello struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	RouteID      string `json:"routeId,omitempty"`
	SupportsTrim bool   `json:"supportsTrim"`
}

// PeerInfo summarizes an allowed connected peer for calibration UI and profiles.
type PeerInfo struct {
	Code         string
	IP           string
	InstallID    string
	Name         string
	RouteID      string
	CanCalibrate bool
	Channel      int
	CalTrimMS    int
	CalActive    bool
}

type calBlock struct {
	target string
	pcm    []byte
}

type calState struct {
	active     bool
	queue      []calBlock
	references [][]float64
	nextRef    int
	remaining  []float64
	pcTurn     bool
}

// ReferenceWindows captures a bounded slice of the original Windows output
// at the start of each PC turn, before the stream is masked for phones.
// Passing nil stops collection and returns ownership of the samples.
func (h *Host) ReferenceWindows(windows [][]float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.cal; c != nil && c.active && !h.shared {
		c.references = windows
		c.nextRef = 0
		c.remaining = nil
		c.pcTurn = false
	}
}

func (c *calState) observeReference(target string, pcm []byte) {
	if len(c.references) == 0 {
		return
	}
	if target == CalTargetPC && !c.pcTurn && c.nextRef < len(c.references) {
		c.remaining = c.references[c.nextRef]
		c.nextRef++
	}
	c.pcTurn = target == CalTargetPC
	for len(c.remaining) > 0 && len(pcm) >= 4 {
		left := int16(binary.LittleEndian.Uint16(pcm))
		right := int16(binary.LittleEndian.Uint16(pcm[2:]))
		c.remaining[0] = float64(int(left)+int(right)) / 65536
		c.remaining = c.remaining[1:]
		pcm = pcm[4:]
	}
}

// BeginCalibration switches the live capture loop into silent calibration mode
// without closing the capture device or changing the host epoch.
func (h *Host) BeginCalibration() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cal = &calState{active: true}
}

// EndCalibration returns the live capture loop back to normal system audio.
func (h *Host) EndCalibration() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cal = nil
}

// EnqueueCalibrationPCM queues 10 ms stereo PCM16 blocks targeted at one output
// ("PC", a peer Code, or "ALL"). Non-target outputs receive zeroed PCM with the
// exact same sequence numbers and presentation timestamps.
func (h *Host) EnqueueCalibrationPCM(target string, pcm []byte) {
	if len(pcm) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cal == nil {
		h.cal = &calState{active: true}
	}
	h.cal.active = true
	for off := 0; off < len(pcm); off += LiveBytes {
		blk := make([]byte, LiveBytes)
		copy(blk, pcm[off:])
		h.cal.queue = append(h.cal.queue, calBlock{target: target, pcm: blk})
	}
}

// CalibrationQueueLen returns how many 10 ms calibration blocks remain queued.
func (h *Host) CalibrationQueueLen() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cal == nil {
		return 0
	}
	return len(h.cal.queue)
}

// nextCapturePCM replaces dst with the next queued calibration block (or silence
// while calibrating between turns), or a one-shot identification ping block
// without changing calibration mode. It returns the target mask and whether dst
// was overridden.
func (h *Host) nextCapturePCM(dst []byte) (target string, active bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cal != nil && h.cal.active {
		if len(h.cal.queue) == 0 {
			clear(dst)
			return CalTargetAll, true
		}
		blk := h.cal.queue[0]
		h.cal.observeReference(blk.target, dst)
		h.cal.queue[0] = calBlock{}
		h.cal.queue = h.cal.queue[1:]
		copy(dst, blk.pcm)
		return blk.target, true
	}
	if len(h.pingQueue) > 0 {
		blk := h.pingQueue[0]
		h.pingQueue[0] = calBlock{}
		h.pingQueue = h.pingQueue[1:]
		copy(dst, blk.pcm)
		return blk.target, true
	}
	return "", false
}

func (h *Host) pushWithTarget(pcm []byte, end time.Time, target string) Packet {
	return h.pushPCM(pcm, end, target)
}

func maskPacketFor(p Packet, recipient string) Packet {
	if p.Target == "" || p.Target == CalTargetAll || p.Target == recipient {
		return p
	}
	masked := p
	masked.PCM = silentPCM[:]
	return masked
}

// ActivePeers returns a snapshot of all currently allowed peers.
func (h *Host) ActivePeers() []PeerInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cleanup(time.Now())
	out := make([]PeerInfo, 0, len(h.peers))
	for _, p := range h.peers {
		if !p.allowed {
			continue
		}
		info := PeerInfo{
			Code:         p.Code,
			IP:           p.IP,
			InstallID:    p.InstallID,
			Name:         p.Name,
			RouteID:      p.RouteID,
			CanCalibrate: p.CanCalibrate,
			Channel:      p.Channel & 3,
		}
		if p.cal != nil && !p.cal.Clear && p.cal.Session != "" {
			if p.cal.ExpiresMS == 0 || time.Now().UnixMilli() < p.cal.ExpiresMS {
				info.CalTrimMS = p.cal.TrimMS
				info.CalActive = true
			}
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		ni, nj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if ni != nj {
			return ni < nj
		}
		if out[i].IP != out[j].IP {
			return out[i].IP < out[j].IP
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// SetPeerCalibration queues a calibration trim command for a connected peer.
// If ttl > 0, the receiver automatically reverts to its manual trim after ttl.
func (h *Host) SetPeerCalibration(code, session string, trimMS int, ttl time.Duration) bool {
	trimMS = max(-10, min(350, trimMS))
	var exp int64
	if ttl > 0 {
		exp = time.Now().Add(ttl).UnixMilli()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.peers {
		if p.allowed && p.Code == code {
			ch := p.Channel & 3
			p.cal = &CalCommand{Session: session, TrimMS: trimMS, ExpiresMS: exp, Channel: &ch}
			return true
		}
	}
	return false
}

// ClearPeerCalibration reverts a peer back to its manual trim.
func (h *Host) ClearPeerCalibration(code string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.peers {
		if p.Code == code {
			ch := p.Channel & 3
			p.cal = &CalCommand{Clear: true, Channel: &ch}
			return
		}
	}
}

// ClearAllCalibrations clears active calibration trims across all peers.
func (h *Host) ClearAllCalibrations() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.peers {
		if p.cal != nil && !p.cal.Clear {
			ch := p.Channel & 3
			p.cal = &CalCommand{Clear: true, Channel: &ch}
		}
	}
}

func (h *Host) handleCalHello(w http.ResponseWriter, r *http.Request, key string, peer *Peer) {
	var hello CalHello
	if err := json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&hello); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	id := strings.TrimSpace(hello.ID)
	name := strings.TrimSpace(hello.Name)
	route := strings.TrimSpace(hello.RouteID)
	if len(id) > 64 {
		id = id[:64]
	}
	if len(name) > 64 {
		name = name[:64]
	}
	if len(route) > 128 {
		route = route[:128]
	}
	// The session may have ended while the client was sending its metadata.
	h.mu.Lock()
	if h.peers[key] != peer || time.Since(peer.seen) > 12*time.Second {
		h.mu.Unlock()
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if id != "" {
		peer.InstallID = id
	}
	peer.Name = name
	peer.RouteID = route
	peer.CanCalibrate = hello.SupportsTrim
	if peer.allowed && peer.hasTrust {
		h.updateTrustedMetaLocked(peer)
	}
	h.mu.Unlock()
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// SetIdentity registers optional stable installation identity and route metadata
// sent to the host after pairing via POST /calibrate/hello.
func (r *Receiver) SetIdentity(id, name, routeID string) {
	r.calMu.Lock()
	defer r.calMu.Unlock()
	r.calHello = &CalHello{
		ID:           strings.TrimSpace(id),
		Name:         strings.TrimSpace(name),
		RouteID:      strings.TrimSpace(routeID),
		SupportsTrim: true,
	}
}

// AutoTrim reports whether a host-applied calibration trim is currently active.
func (r *Receiver) AutoTrim() (active bool, trimMS int) {
	if !r.autoActive.Load() {
		return false, 0
	}
	if exp := r.autoExpires.Load(); exp > 0 && time.Now().UnixMilli() >= exp {
		r.autoActive.Store(false)
		return false, 0
	}
	return true, int(r.autoTrim.Load())
}

// EffectiveDelay returns the active delay in ms (host calibration trim when
// active and unexpired, otherwise the user's manual delay).
func (r *Receiver) EffectiveDelay() int {
	if active, ms := r.AutoTrim(); active {
		return ms
	}
	return int(r.delay.Load())
}

func (r *Receiver) applyCalCommand(cmd *CalCommand) {
	if cmd == nil {
		return
	}
	if cmd.Channel != nil {
		r.hostChannel.Store(int32(*cmd.Channel & 3))
		r.hostChannelSet.Store(true)
	}
	if cmd.Clear {
		r.autoActive.Store(false)
		r.autoExpires.Store(0)
		return
	}
	if cmd.Session == "" {
		// Channel-only update; leave the receiver's manual/existing trim untouched.
		return
	}
	if cmd.ExpiresMS > 0 && time.Now().UnixMilli() >= cmd.ExpiresMS {
		r.autoActive.Store(false)
		r.autoExpires.Store(0)
		return
	}
	trim := max(-10, min(350, cmd.TrimMS))
	r.autoTrim.Store(int32(trim))
	r.autoExpires.Store(cmd.ExpiresMS)
	r.autoActive.Store(true)
}

func (r *Receiver) sendCalHello(ctx context.Context, client *http.Client, url, key string) {
	r.calMu.Lock()
	hello := r.calHello
	r.calMu.Unlock()
	if hello == nil {
		return
	}
	body, err := json.Marshal(hello)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url+"/calibrate/hello", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Soryvu", "1")
	req.Header.Set("X-Session", key)
	res, err := client.Do(req)
	if err != nil {
		return
	}
	res.Body.Close()
}
