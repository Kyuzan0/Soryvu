package main

import (
	"testing"
	"time"

	"soryvu/internal/lan"
	"soryvu/mobile/playbackcapture"
)

func TestOldCaptureCannotStopNewSession(t *testing.T) {
	m := &mobile{captureSession: "new", captureStarting: true, captureGen: 3}
	m.receiveCaptureState(playbackcapture.StateEvent{Session: "old", State: "stopped"})
	if m.captureSession != "new" || !m.captureStarting || m.captureGen != 3 {
		t.Fatal("old callback cancelled new consent")
	}
}

func TestHostChannelWatchMount(t *testing.T) {
	for ch := range lan.Channels {
		if shouldUpdatePeerChannel(ch, 0, ch) {
			t.Fatal("mount wrote channel", ch)
		}
		if !shouldUpdatePeerChannel(ch, ch, (ch+1)%len(lan.Channels)) {
			t.Fatal("user change ignored", ch)
		}
	}
}

func TestCaptureReadTimingAndGaps(t *testing.T) {
	h := lan.New()
	h.Live()
	p := &capturePump{session: "s", host: h}
	now := time.UnixMilli(5000)
	push := func(seq uint64, age int64, size int) {
		p.process(playbackcapture.Chunk{Session: "s", Seq: seq, ReadEndMS: now.UnixMilli() - age, PCM: make([]byte, size)}, now)
	}
	push(1, 100, lan.LiveBytes)
	push(2, 30, lan.LiveBytes/2)
	push(4, 20, lan.LiveBytes/2)
	if p.Stats().Blocks != 0 || p.Stats().Drops != 1 {
		t.Fatal("stale or discontinuous block was published")
	}
	push(5, 20, lan.LiveBytes/2)
	push(5, 20, lan.LiveBytes)
	push(6, 10, lan.LiveBytes)
	push(7, 0, lan.LiveBytes)
	if st := p.Stats(); st.Blocks != 3 || st.Reanchors != 0 || st.MaxDriftMS != 0 || !p.clock.lastEnd.Equal(now) {
		t.Fatalf("bad burst timing: %+v", st)
	}
}

func TestCaptureClockMultiBlockAndDriftReanchor(t *testing.T) {
	var clk captureClock
	base := time.Now()
	// Three 10 ms blocks arriving in a single burst must stay continuous.
	e1, r1, _ := clk.next(base, playbackcapture.FrameCount)
	e2, r2, _ := clk.next(base, playbackcapture.FrameCount)
	e3, r3, _ := clk.next(base, playbackcapture.FrameCount)
	if r1 || r2 || r3 {
		t.Fatal("unexpected reanchor during normal burst")
	}
	if !e2.Equal(e1.Add(lan.LiveBlock)) || !e3.Equal(e2.Add(lan.LiveBlock)) {
		t.Fatalf("expected 10 ms spacing, got e1=%v e2=%v e3=%v", e1, e2, e3)
	}

	// Large overrun (> 25 ms drift) re-anchors cleanly without stalling.
	later := base.Add(80 * time.Millisecond)
	e4, r4, drift := clk.next(later, playbackcapture.FrameCount)
	if !r4 || drift <= 25 || !e4.Equal(later) {
		t.Fatalf("expected reanchor at 80ms gap, got reanchor=%v drift=%.1f e4=%v", r4, drift, e4)
	}
}

func TestCapturePumpRejectsStaleSessionAndHandlesPartialBlocks(t *testing.T) {
	h := lan.New()
	h.Live()
	pump := newCapturePump("sess-active", h)
	defer pump.Stop()

	// Stale session chunk must be ignored.
	if pump.Enqueue(playbackcapture.Chunk{Session: "sess-old", PCM: make([]byte, lan.LiveBytes)}) {
		t.Fatal("stale session chunk must be rejected")
	}

	// Two half-blocks reassemble into one full 1,920-byte block.
	half := lan.LiveBytes / 2
	if !pump.Enqueue(playbackcapture.Chunk{Session: "sess-active", PCM: make([]byte, half)}) {
		t.Fatal("first half rejected")
	}
	if !pump.Enqueue(playbackcapture.Chunk{Session: "sess-active", PCM: make([]byte, half), Signal: true, Samples: 480}) {
		t.Fatal("second half rejected")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if st := pump.Stats(); st.Blocks == 1 {
			if st.SignalBlocks != 1 || st.LastSamples != 480 {
				t.Fatalf("unexpected stats: %+v", st)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected 1 assembled block, got %+v", pump.Stats())
}

func TestCapturePumpDropsOldestOnBackpressure(t *testing.T) {
	h := lan.New()
	h.Live()
	pump := &capturePump{
		session: "sess-bp",
		host:    h,
		queue:   make(chan playbackcapture.Chunk, 2),
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	// Do not start worker so queue fills deterministically.
	for i := 0; i < 5; i++ {
		pump.Enqueue(playbackcapture.Chunk{Session: "sess-bp", Seq: uint64(i + 1), PCM: make([]byte, lan.LiveBytes)})
	}
	if len(pump.queue) != 2 {
		t.Fatalf("expected bounded queue len=2, got %d", len(pump.queue))
	}
	if st := pump.Stats(); st.Drops != 3 {
		t.Fatalf("expected 3 dropped oldest blocks, got %d", st.Drops)
	}
}
