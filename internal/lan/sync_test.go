package lan

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestClockRouteChange(t *testing.T) {
	var c clockFilter
	if c.observe(504, 0, 8) != 500 {
		t.Fatal("initial")
	}
	if c.observe(1000, 0, 800) != 500 {
		t.Fatal("accepted slow outlier")
	}
	for i := 0; i < 42; i++ {
		c.observe(544, 0, 12)
	}
	if math.Abs(c.offset-538) > 1 {
		t.Fatal("stale offset", c.offset)
	}
}
func TestHostOutputLag(t *testing.T) {
	h := New()
	start := time.Now()
	h.File(make([]byte, 192000), 48000, 2, start, 4*time.Second)
	for i := 0; i < 32; i++ {
		h.Observe(start.Add(200*time.Millisecond), 4*time.Second+145*time.Millisecond)
	}
	f := h.frame(start.Add(200*time.Millisecond), 0, 0)
	if f.HostLag < 54 || f.HostLag > 55 {
		t.Fatal(f.HostLag)
	}
	h.Live()
	if h.frame(start, 0, 0).HostLag != 0 {
		t.Fatal("file lag leaked into capture")
	}
}
func TestClockSlew(t *testing.T) {
	for _, drift := range []int64{-60, 60} {
		d := timeline{rate: 48000, channels: 2, next: 480000}
		for i := int64(0); i < 1500; i++ {
			if i%8 == 0 {
				d.follow(10000+i*10+drift+i/250, time.Duration(i)*10*time.Millisecond)
			}
			n := d.advance(480)
			if n < 476 || n > 484 {
				t.Fatal("unbounded rate", n)
			}
			d.next += int64(n)
		}
		if err := abs64(d.next - (d.origin + d.decoded)); err > 110 {
			t.Fatal("did not converge", err)
		}
	}
}
func TestManualTrimPreserved(t *testing.T) {
	r := &Receiver{}
	r.Volume(100)
	r.Delay(5)
	now := time.Now().UnixMilli() + 40
	d := timeline{receiver: r, rate: 48000, channels: 1, next: now * 48, origin: now * 48, locked: true, queue: []Packet{{At: now, PCM: []byte{0, 64}}}}
	b := make([]float32, 480)
	d.Read(b)
	if b[240] != .5 || b[0] != 0 {
		t.Fatal("manual correction lost")
	}
}

func TestLivePacketTargetGlobal(t *testing.T) {
	// Direct mode adds one fixed global offset (+55 ms) regardless of peer jitter.
	if got := livePacketTarget(1000, true); got != 1055 {
		t.Fatalf("direct target = %d, want 1055", got)
	}
	// Shared VB-CABLE mode keeps the host's exact timestamp untouched.
	if got := livePacketTarget(1000, false); got != 1000 {
		t.Fatalf("shared target = %d, want 1000", got)
	}
}

type syncRoundTrip func(*http.Request) (*http.Response, error)

func (f syncRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWarmupClockCollectsSamples(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: syncRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		b, _ := json.Marshal(Packet{Mode: "live", Epoch: 2, Now: time.Now().UnixMilli() + 25})
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(string(b))),
			Header:     make(http.Header),
		}, nil
	})}
	r := &Receiver{}
	var cf clockFilter
	r.warmupClock(context.Background(), "https://127.0.0.1:4318", "k", 2, &cf, client)
	if calls != 5 {
		t.Fatalf("warmup probes = %d, want 5", calls)
	}
	if math.Abs(cf.offset-25) > 5 {
		t.Fatalf("expected warmup offset near +25 ms, got %.2f", cf.offset)
	}
}

func TestFollowWithoutDoubleLookaheadStaysNeutral(t *testing.T) {
	// Simulate steady live playback where Read() keeps t.next 40 ms ahead of
	// wall+clock and Position() trails decoded frames by that 40 ms lookahead.
	const wallMS int64 = 10000
	d := &timeline{
		rate:     48000,
		channels: 2,
		decoded:  480 * 100,          // 1000 ms decoded
		next:     (wallMS + 40) * 48, // Read() +40 ms lookahead
	}
	m := playback{t: d}
	pos := 960 * time.Millisecond // heard = decoded - 40 ms lookahead

	// Exercise playback.go's exact reference calculation: advance(480) stays neutral.
	m.followReference(wallMS, 0, 0, pos)
	if n := d.advance(480); n != 480 {
		t.Fatalf("advance via playback.followReference = %d, want 480 (double-counted +40ms?)", n)
	}

	// Verify shift/hostLag offset propagates cleanly without adding lookahead twice.
	dShifted := &timeline{
		rate:     48000,
		channels: 2,
		decoded:  480 * 100,
		next:     (wallMS + 15 + 40) * 48,
	}
	ms := playback{t: dShifted}
	ms.followReference(wallMS, 25, 10, pos)
	if ms.t.clock != 15 {
		t.Fatalf("clock = %d, want 15", ms.t.clock)
	}
	if n := dShifted.advance(480); n != 480 {
		t.Fatalf("shifted advance via playback.followReference = %d, want 480", n)
	}
}

func TestStreamHeartbeatDoesNotBlockFrames(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pr, pw := io.Pipe()
	hbStarted := make(chan struct{})
	var hbCalls int
	client := &http.Client{Transport: syncRoundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Path, "/stream") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       pr,
				Header:     make(http.Header),
			}, nil
		}
		hbCalls++
		if hbCalls > 5 {
			if hbCalls == 6 {
				close(hbStarted)
			}
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
		b, _ := json.Marshal(Packet{Mode: "live", Epoch: 1, Now: time.Now().UnixMilli()})
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(string(b))),
			Header:     make(http.Header),
		}, nil
	})}

	done := make(chan struct{})
	go func() {
		defer close(done)
		r := &Receiver{}
		var cf clockFilter
		var pl playback
		r.stream(ctx, "https://127.0.0.1:4318", "k", 1, &cf, &pl, client)
	}()

	// Wait until the first post-warmup heartbeat is actively blocked.
	select {
	case <-hbStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("heartbeat never started")
	}

	// Write 10 frames (> channel buffer 4) synchronously while heartbeat is blocked.
	// Using an out-of-window timestamp avoids opening audio hardware while still
	// proving the main select loop drains frames without waiting for HTTP.
	wrote := make(chan error, 1)
	go func() {
		var rec [recordSize]byte
		staleAt := uint64(time.Now().UnixMilli() - 5000)
		for i := uint32(1); i <= 10; i++ {
			binary.LittleEndian.PutUint32(rec[:4], i)
			binary.LittleEndian.PutUint64(rec[4:12], staleAt)
			if _, err := pw.Write(rec[:]); err != nil {
				wrote <- err
				return
			}
		}
		wrote <- nil
	}()

	select {
	case err := <-wrote:
		if err != nil {
			t.Fatalf("pipe write failed: %v", err)
		}
	case <-time.After(150 * time.Millisecond):
		t.Fatal("frame consumption stalled while heartbeat HTTP request was blocked")
	}

	cancel()
	pw.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream() did not exit promptly after cancel")
	}
}
