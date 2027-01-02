package main

import (
	"math"
	"sync"
	"time"

	"soryvu/internal/lan"
	"soryvu/mobile/playbackcapture"
)

const (
	captureQueueCap   = 32 // ~320 ms max buffered blocks off the UI thread
	captureDriftLimit = 25 * time.Millisecond
)

// CaptureStats records lightweight diagnostic counters without audio content.
type CaptureStats struct {
	Blocks       uint64
	Drops        uint64
	SignalBlocks uint64
	Reanchors    uint64
	MaxDriftMS   float64
	LastSamples  int64
}

// captureClock maps AudioRecord sample counters onto wall-clock host times
// while staying inside Host.pushPCM's ±25 ms continuity window.
type captureClock struct {
	origin  time.Time
	samples int64
	lastEnd time.Time
}

func (c *captureClock) next(now time.Time, deltaFrames int64) (end time.Time, reanchored bool, driftMS float64) {
	if c.origin.IsZero() {
		c.origin = now
		c.samples = 0
		c.lastEnd = now
		return now, false, 0
	}
	c.samples += deltaFrames
	est := c.origin.Add(time.Duration(c.samples) * time.Second / playbackcapture.SampleRate)
	drift := now.Sub(est)
	driftMS = math.Abs(float64(drift.Microseconds()) / 1000.0)
	if drift > captureDriftLimit {
		// Re-anchor smoothly after AudioRecord overrun/drop or route change
		// so bursts don't drift permanently behind real time.
		c.origin = now
		c.samples = 0
		c.lastEnd = now
		return now, true, driftMS
	}
	if !est.After(c.lastEnd) {
		est = c.lastEnd.Add(lan.LiveBlock)
	}
	c.lastEnd = est
	return est, false, driftMS
}

// capturePump decouples native PCM callbacks from lan.Host.Push using a
// bounded queue, rejects stale session callbacks, and reassembles exact 10 ms
// blocks (lan.LiveBytes) from partial reads.
type capturePump struct {
	session string
	host    *lan.Host
	queue   chan playbackcapture.Chunk
	stopCh  chan struct{}
	doneCh  chan struct{}
	once    sync.Once

	mu      sync.Mutex
	stats   CaptureStats
	pending []byte
	clock   captureClock
	lastSeq uint64
}

func newCapturePump(session string, host *lan.Host) *capturePump {
	p := &capturePump{
		session: session,
		host:    host,
		queue:   make(chan playbackcapture.Chunk, captureQueueCap),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	go p.run()
	return p
}

// Enqueue accepts a chunk if it belongs to this active session. On backpressure
// the oldest queued block is dropped so live playback never blocks or stalls.
func (p *capturePump) Enqueue(chunk playbackcapture.Chunk) bool {
	if chunk.Session != p.session || len(chunk.PCM) == 0 {
		return false
	}
	select {
	case <-p.stopCh:
		return false
	default:
	}
	select {
	case p.queue <- chunk:
		return true
	default:
		// Drop oldest block to keep latency bounded.
		select {
		case <-p.queue:
			p.mu.Lock()
			p.stats.Drops++
			p.mu.Unlock()
		default:
		}
		select {
		case p.queue <- chunk:
			return true
		default:
			p.mu.Lock()
			p.stats.Drops++
			p.mu.Unlock()
			return false
		}
	}
}

func (p *capturePump) Stats() CaptureStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stats
}

func (p *capturePump) Stop() {
	p.once.Do(func() {
		close(p.stopCh)
	})
	<-p.doneCh
}

func (p *capturePump) run() {
	defer close(p.doneCh)
	defer func() {
		// Drain remaining stale blocks before leaving host ready.
		for {
			select {
			case <-p.queue:
			default:
				p.mu.Lock()
				p.pending = nil
				p.mu.Unlock()
				return
			}
		}
	}()
	for {
		select {
		case <-p.stopCh:
			return
		case chunk := <-p.queue:
			p.process(chunk, time.Now())
		}
	}
}

func (p *capturePump) process(chunk playbackcapture.Chunk, now time.Time) {
	if chunk.Session != p.session || p.host == nil {
		return
	}
	if chunk.ReadEndMS > 0 {
		readEnd := time.UnixMilli(chunk.ReadEndMS)
		// The stream skips packets after their scheduled playback deadline.
		// Do not retimestamp an old UI backlog as freshly captured audio.
		if now.Sub(readEnd) >= lan.DirectLead || readEnd.Sub(now) > captureDriftLimit {
			p.mu.Lock()
			p.stats.Drops++
			p.mu.Unlock()
			p.pending = nil
			return
		}
		now = readEnd
	}
	if chunk.Seq != 0 {
		if chunk.Seq <= p.lastSeq {
			return
		}
		if p.lastSeq != 0 && chunk.Seq != p.lastSeq+1 {
			p.pending = nil
			p.clock = captureClock{}
		}
		p.lastSeq = chunk.Seq
	}
	p.pending = append(p.pending, chunk.PCM...)
	// The last complete block ends at delivery, not the first one.
	if n := len(p.pending) / lan.LiveBytes; n > 1 {
		now = now.Add(-time.Duration(n-1) * lan.LiveBlock)
	}
	for len(p.pending) >= lan.LiveBytes {
		block := p.pending[:lan.LiveBytes] // Host.Push copies the PCM.
		p.pending = p.pending[lan.LiveBytes:]

		prior := p.clock
		end, reanchored, driftMS := p.clock.next(now, playbackcapture.FrameCount)
		tooEarly := end.Sub(now) > captureDriftLimit
		now = now.Add(lan.LiveBlock)
		if tooEarly {
			p.mu.Lock()
			p.stats.Drops++
			p.mu.Unlock()
			p.clock = prior
			continue
		}
		p.host.Push(block, end)

		p.mu.Lock()
		p.stats.Blocks++
		if chunk.Signal {
			p.stats.SignalBlocks++
		}
		if reanchored {
			p.stats.Reanchors++
		}
		if driftMS > p.stats.MaxDriftMS {
			p.stats.MaxDriftMS = driftMS
		}
		if chunk.Samples > 0 {
			p.stats.LastSamples = chunk.Samples
		} else {
			p.stats.LastSamples += playbackcapture.FrameCount
		}
		p.mu.Unlock()
	}
}
