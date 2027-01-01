package lan

import (
	"encoding/binary"
	"math"
)

const (
	ChannelStereo = 0
	ChannelLeft   = 1
	ChannelRight  = 2
	ChannelMono   = 3
)

// applyChannelPCM transforms interleaved 16-bit little-endian stereo PCM frames
// according to ch (0=Stereo, 1=Left->L/L, 2=Right->R/R, 3=Mono->(L+R)/2).
// dst and src may alias.
func applyChannelPCM(dst, src []byte, ch int) {
	n := min(len(dst), len(src))
	if ch == ChannelStereo {
		copy(dst[:n], src[:n])
		return
	}
	for i := 0; i+4 <= n; i += 4 {
		l := int16(binary.LittleEndian.Uint16(src[i:]))
		r := int16(binary.LittleEndian.Uint16(src[i+2:]))
		var v int16
		switch ch {
		case ChannelLeft:
			v = l
		case ChannelRight:
			v = r
		case ChannelMono:
			v = int16((int32(l) + int32(r)) / 2)
		default:
			copy(dst[i:i+4], src[i:i+4])
			continue
		}
		u := uint16(v)
		binary.LittleEndian.PutUint16(dst[i:], u)
		binary.LittleEndian.PutUint16(dst[i+2:], u)
	}
}

// buildPeerCal returns a fresh immutable CalCommand snapshot combining the
// peer's active calibration trim (if any) and host-assigned channel.
func (h *Host) buildPeerCalLocked(p *Peer) *CalCommand {
	ch := p.Channel & 3
	var cmd CalCommand
	if p.cal != nil {
		cmd = *p.cal
	}
	cmd.Channel = &ch
	return &cmd
}

// SetPeerChannel assigns a stereo routing mode (0..3) to a connected peer.
// Mixing happens on the host immediately (works on legacy APKs and browsers),
// while the optional CalCommand.Channel notifies v0.6.2+ receivers so they do
// not double-filter locally.
func (h *Host) SetPeerChannel(code string, ch int) bool {
	ch &= 3
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.peers {
		if p.allowed && p.Code == code {
			p.Channel = ch
			p.cal = h.buildPeerCalLocked(p)
			if p.hasTrust {
				h.updateTrustedMetaLocked(p)
			}
			return true
		}
	}
	return false
}

// SetLocalChannel sets the stereo routing mode (0..3) for the local PC monitor
// used in Sinkron PC + HP mode.
func (h *Host) SetLocalChannel(ch int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.localChannel = ch & 3
}

// LocalChannel returns the local PC monitor's current channel mode (0..3).
func (h *Host) LocalChannel() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.localChannel & 3
}

// SwapChannels swaps Left (1) and Right (2) across the local PC monitor and all
// allowed peers, returning how many outputs changed.
func (h *Host) SwapChannels() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	changed := 0
	switch h.localChannel {
	case ChannelLeft:
		h.localChannel = ChannelRight
		changed++
	case ChannelRight:
		h.localChannel = ChannelLeft
		changed++
	}
	for _, p := range h.peers {
		if !p.allowed {
			continue
		}
		switch p.Channel {
		case ChannelLeft:
			p.Channel = ChannelRight
			p.cal = h.buildPeerCalLocked(p)
			if p.hasTrust {
				h.updateTrustedMetaLocked(p)
			}
			changed++
		case ChannelRight:
			p.Channel = ChannelLeft
			p.cal = h.buildPeerCalLocked(p)
			if p.hasTrust {
				h.updateTrustedMetaLocked(p)
			}
			changed++
		}
	}
	return changed
}

// PingSpeaker queues a short identification chime strictly for target ("PC" or
// peer Code) without interrupting calibration state or leaving live audio muted.
func (h *Host) PingSpeaker(target string) {
	const pingMS = 220
	const rate = 48000
	n := rate * pingMS / 1000
	pcm := make([]byte, n*4)
	edge := max(1, n/10)
	for i := 0; i < n; i++ {
		env := 1.0
		if i < edge {
			env = 0.5 * (1 - math.Cos(math.Pi*float64(i)/float64(edge)))
		} else if i >= n-edge {
			env = 0.5 * (1 - math.Cos(math.Pi*float64(n-1-i)/float64(edge)))
		}
		freq := 660.0
		if i > n/2 {
			freq = 880.0
		}
		sample := int16(math.Round(0.16 * env * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)) * 32767))
		u := uint16(sample)
		binary.LittleEndian.PutUint16(pcm[4*i:], u)
		binary.LittleEndian.PutUint16(pcm[4*i+2:], u)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mode != "live" {
		return
	}
	for off := 0; off < len(pcm); off += LiveBytes {
		blk := make([]byte, LiveBytes)
		copy(blk, pcm[off:])
		h.pingQueue = append(h.pingQueue, calBlock{target: target, pcm: blk})
	}
}

// HostChannel reports whether the host is currently overriding channel routing
// for this receiver (and which channel index 0..3 is active).
func (r *Receiver) HostChannel() (active bool, ch int) {
	if !r.hostChannelSet.Load() {
		return false, 0
	}
	return true, int(r.hostChannel.Load())
}
