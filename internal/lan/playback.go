package lan

import (
	"github.com/egoist/mygo/audio"
	"time"
)

// All desktop outputs use the same presentation clock, including the PC
// monitor of the cable. Never hold the timeline mutex across mixer calls.
type playback struct {
	localMonitor bool
	t            *timeline
	p            *audio.Player
	epoch        int
}

func (m *playback) close() {
	if m.p != nil {
		m.p.Close()
		m.p = nil
		m.t = nil
	}
}

// followReference updates the timeline clock and aligns follow() with the
// live wall clock so Read()'s +40 ms lookahead is never double-counted.
func (m *playback) followReference(nowMS, shift, hostLag int64, pos time.Duration) {
	m.t.clock = shift - hostLag
	m.t.follow(nowMS+m.t.clock, pos)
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
		m.t.localMonitor = m.localMonitor
		m.p = audio.NewPlayer(m.t)
	}
	pos := m.p.Position()
	t := m.t
	t.mu.Lock()
	m.followReference(time.Now().UnixMilli(), shift, f.HostLag, pos)
	t.queue = append(t.queue, f)
	// Keep 80 blocks (800 ms) so SharedLead (160 ms) + max trim (+350 ms) retains
	// generous jitter headroom before older packets are evicted.
	if len(t.queue) > 80 {
		t.queue[0] = Packet{}
		t.queue = t.queue[1:]
	}
	t.mu.Unlock()
	if !m.p.Playing() {
		m.p.Play()
	}
}
