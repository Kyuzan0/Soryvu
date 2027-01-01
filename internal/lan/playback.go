package lan

import (
	"github.com/egoist/mygo/audio"
	"time"
)

// All desktop outputs use the same presentation clock, including the PC
// monitor of the cable. Never hold the timeline mutex across mixer calls.
type playback struct {
	t     *timeline
	p     *audio.Player
	epoch int
}

func (m *playback) close() {
	if m.p != nil {
		m.p.Close()
		m.p = nil
		m.t = nil
	}
}
func (m *playback) feed(r *Receiver, f Packet, shift int64) {
	if r.Paused() {
		m.close()
		return
	}
	if m.t == nil || m.epoch != f.Epoch || m.t.rate != f.Rate || m.t.channels != f.Channels {
		m.close()
		m.epoch = f.Epoch
		m.t = &timeline{receiver: r, rate: f.Rate, channels: f.Channels, clock: shift - f.HostLag, live: f.Mode == "live" || f.Mode == ""}
		m.p = audio.NewPlayer(m.t)
	}
	pos := m.p.Position()
	t := m.t
	t.mu.Lock()
	t.clock = shift - f.HostLag
	// m.p.Position() tracks what the mixer has actually played, so compare it
	// against the live wall clock without double-counting Read's +40 ms lookahead.
	t.follow(time.Now().UnixMilli()+t.clock, pos)
	t.queue = append(t.queue, f)
	if len(t.queue) > 56 {
		t.queue[0] = Packet{}
		t.queue = t.queue[1:]
	}
	t.mu.Unlock()
	if !m.p.Playing() {
		m.p.Play()
	}
}
