package lan

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"

	"net/http"
	"net/http/httptest"
	"soryvu/internal/audio"
	"testing"
	"time"
)

func call(h *Host, path, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, nil)
	req.Header.Set("X-Soryvu", "1")
	req.Header.Set("X-Session", key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}
func TestPermission(t *testing.T) {
	h := New()
	h.File(make([]byte, 192000), 48000, 2, time.Now(), 0)
	if call(h, "/frame", "").Code != 403 {
		t.Fatal("anonymous access")
	}
	var j struct{ Key, Code string }
	for _, allow := range []bool{false, true} {
		json.Unmarshal(call(h, "/join", "").Body.Bytes(), &j)
		if w := call(h, "/frame", j.Key); w.Code != 202 || w.Body.Len() != 0 {
			t.Fatal("leaked pending audio")
		}
		h.Decide(j.Code, allow)
		w := call(h, "/frame", j.Key)
		if !allow {
			if w.Code != 403 {
				t.Fatal("rejected speaker")
			}
			continue
		}
		var f Packet
		if json.Unmarshal(w.Body.Bytes(), &f) != nil || len(f.PCM) != 15360 {
			t.Fatal("missing audio")
		}
		h.Idle()
		if bytes.Contains(call(h, "/frame", j.Key).Body.Bytes(), []byte("AAAA")) {
			t.Fatal("stale audio")
		}
		h.cleanup(time.Now().Add(13 * time.Second))
		if call(h, "/frame", j.Key).Code != 403 {
			t.Fatal("expired access")
		}
	}
}
func TestTimeline(t *testing.T) {
	h := New()
	now := time.Now()
	h.File(make([]byte, 192000*3), 48000, 2, now, 0)
	f := h.frame(now.Add(time.Second), 0, 0)
	if f.Seq != 13 || f.At != now.UnixMilli()+960 {
		t.Fatal("late join", f.Seq)
	}
	h.File(make([]byte, 192000), 48000, 2, now, 0)
	if h.frame(now, f.Epoch, 999).Seq != 1 {
		t.Fatal("stale cursor")
	}
	h.Live()
	for i := 0; i < 30; i++ {
		h.Push(make([]byte, LiveBytes), now.Add(time.Duration(i)*LiveBlock))
	}
	if len(h.ring) != 24 {
		t.Fatal("unbounded ring")
	}
	f = h.frame(now.Add(30*LiveBlock), 0, 0)
	if len(f.PCM) != LiveBytes || f.Seq <= 18 {
		t.Fatal("bad live frame")
	}
	h.Idle()
	if h.frame(now, 0, 0).PCM != nil {
		t.Fatal("leak")
	}
}
func TestSamples(t *testing.T) {
	r := &Receiver{}
	r.Volume(50)
	now := (time.Now().UnixMilli() + 40)
	d := &timeline{rate: 48000, channels: 2, receiver: r, next: now * 48, queue: []Packet{{At: now, PCM: []byte{0, 64, 0, 192}}}}
	buf := make([]float32, 6)
	d.Read(buf)
	if buf[0] != .25 || buf[1] != -.25 || buf[2] != 0 {
		t.Fatal(buf)
	}
}
func TestReceive(t *testing.T) {
	h := New()
	srv := httptest.NewTLSServer(h)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &Receiver{done: make(chan struct{})}
	r.status.Store("")
	r.pin = fingerprint(srv.Certificate().Raw)
	go r.listen(ctx, srv.URL)
	wait := func(cond func() bool) {
		until := time.Now().Add(4 * time.Second)
		for !cond() {
			if time.Now().After(until) {
				t.Fatal(r.Status())
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	wait(func() bool { p, _ := h.Peers(); return p.Code != "" })
	p, _ := h.Peers()
	h.Decide(p.Code, true)
	h.File(audio.Demo()[44:], 48000, 2, time.Now(), 0)
	wait(func() bool {
		return r.Status() == "Terhubung · Streaming" || r.Status() == "Periksa keluaran audio"
	})
	wait(func() bool { return r.rendered.Load() > 4800 })
	h.Idle()
	wait(func() bool { return r.Status() == "Terhubung · Menunggu audio" })
	produce := func(n int) {
		for i := 0; i < n; i++ {
			h.Push(make([]byte, LiveBytes), time.Now())
			time.Sleep(LiveBlock)
		}
	}
	before := r.rendered.Load()
	h.beginLive(true)
	produce(65)
	wait(func() bool { return r.rendered.Load() > before+4800 })
	r.SetPaused(true)
	produce(30)
	muted := r.rendered.Load()
	produce(30)
	if r.rendered.Load() != muted || r.State() != Receiving {
		t.Fatal("pause must retain live session without rendering")
	}
	r.SetPaused(false)
	produce(60)
	wait(func() bool { return r.rendered.Load() > muted+4800 })
	cancel()
	wait(r.Ended)
}

func TestMobilePresentationOnWire(t *testing.T) {
	h := New()
	h.peers["test"] = &Peer{allowed: true, seen: time.Now()}
	for _, tc := range []struct {
		name  string
		begin func()
		want  int64
	}{
		{"fast", h.LiveMobile, 85},
		{"stable", h.Live, 110},
		{"fastAgain", h.LiveMobile, 85},
		{"cable", func() { h.beginLive(true) }, 160},
		{"desktop", h.Live, 110},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.begin()
			start := time.Now().Add(time.Second)
			p := h.Push(make([]byte, LiveBytes), start.Add(LiveBlock))
			ctx, cancel := context.WithCancel(context.Background())
			cancel() // stream sends the queued record, then exits instead of waiting
			req := httptest.NewRequest("POST", fmt.Sprintf("/stream?epoch=%d", p.Epoch), nil).WithContext(ctx)
			w := httptest.NewRecorder()
			h.stream(w, req, "test", p.Epoch)
			b := w.Body.Bytes()
			if len(b) != recordSize {
				t.Fatalf("record length %d", len(b))
			}
			at := livePacketTarget(int64(binary.LittleEndian.Uint64(b[4:])), b[12] == 0)
			if got := at - start.UnixMilli(); got != tc.want {
				t.Fatalf("target %d ms, want %d", got, tc.want)
			}
		})
	}
}

func TestLiveLatency(t *testing.T) {
	h := New()
	for _, tc := range []struct {
		shared bool
		ms     int64
	}{{false, 55}, {true, 160}} {
		h.beginLive(tc.shared)
		start := time.Now()
		for i := 0; i < 1000; i++ {
			end := start.Add(time.Duration(i+1) * LiveBlock)
			pkt := h.Push(make([]byte, LiveBytes), end)
			if lag := pkt.At - end.UnixMilli() + 10; lag != tc.ms {
				t.Fatal("latency", lag)
			}
		}
		if call(h, "/stream?epoch=1", "unknown").Code != 403 {
			t.Fatal("open stream")
		}
	}
}

func TestSignalExpiry(t *testing.T) {
	h := New()
	h.beginLive(true)
	b := make([]byte, LiveBytes)
	h.Push(b, time.Now())
	if h.HasSignal() {
		t.Fatal("silence")
	}
	b[1] = 8
	h.Push(b, time.Now())
	if !h.HasSignal() {
		t.Fatal("signal missing")
	}
	h.Idle()
	if h.HasSignal() {
		t.Fatal("stale signal")
	}
}

func TestAdvanceOnlyLocalMonitor(t *testing.T) {
	for _, tc := range []struct {
		local               bool
		delay, blocks, want int
	}{
		{true, -40, 16, 5},
		{true, -100, 16, 9},
		{false, -80, 16, 2},
		{true, -80, 3, 3},
		{true, 0, 16, 1},
	} {
		r := &Receiver{}
		r.Volume(100)
		r.Delay(tc.delay)
		start := time.Now().UnixMilli() + 40
		d := timeline{rate: 48000, channels: 2, receiver: r, next: start * 48, live: true, localMonitor: tc.local}
		for i := 0; i < tc.blocks; i++ {
			pcm := make([]byte, LiveBytes)
			pcm[1] = byte(i + 1)
			d.queue = append(d.queue, Packet{At: start + int64(i*10), PCM: pcm})
		}
		buf := make([]float32, 960)
		d.Read(buf)
		if got := int(buf[0] * 128); got != tc.want {
			t.Fatalf("%+v: got block %d", tc, got)
		}
	}
}

func TestLiveMonitorChangeDuringPlayback(t *testing.T) {
	r := &Receiver{}
	r.Volume(100)
	start := time.Now().UnixMilli() + 40
	d := timeline{rate: 48000, channels: 2, receiver: r, next: start * 48, live: true}
	buf := make([]float32, 960)
	for i := 0; i < 32; i++ {
		pcm := make([]byte, LiveBytes)
		pcm[1] = byte(i + 1)
		d.queue = append(d.queue, Packet{At: start + int64(i*10), PCM: pcm})
	}
	for i := 0; i < 32; i++ {
		if i == 5 {
			r.Delay(80)
		}
		if i == 24 {
			r.Delay(0)
		}
		d.clock = start + int64(i*10) - time.Now().UnixMilli() - 40
		d.Read(buf)
		want := i + 1
		switch {
		case i >= 5 && i < 13:
			want = 0
		case i >= 13 && i < 24:
			want -= 8
		}
		if got := int(buf[0] * 128); got != want {
			t.Fatalf("block %d: got %d, want %d", i, got, want)
		}
	}
}

func TestMonitorDelayKeepsRemoteOnSchedule(t *testing.T) {
	for _, ms := range []int{10, 80, 350} {
		pc, phone := &Receiver{}, &Receiver{}
		pc.Delay(ms)
		for _, r := range []*Receiver{pc, phone} {
			r.Volume(100)
			now := time.Now().UnixMilli() + 40
			pcm := make([]byte, LiveBytes)
			pcm[1] = 64
			d := timeline{rate: 48000, channels: 2, receiver: r, next: now * 48, live: true,
				queue: []Packet{{At: now, PCM: pcm}}}
			buf := make([]float32, 960)
			if r == pc {
				d.Read(buf)
				if buf[0] != 0 || len(d.queue) != 1 {
					t.Fatal("monitor did not retain pulse", ms)
				}
				// Simulate the mixer reaching the delayed presentation time.
				d.next = (now + int64(ms)) * 48
				d.clock = int64(ms)
			}
			d.Read(buf)
			if buf[0] != .5 || r.rendered.Load() != 480 {
				t.Fatal("pulse missed its target", ms, r == pc)
			}
		}
	}
}

func TestLiveTrimAndChannel(t *testing.T) {
	for _, ms := range []int{-350, 0, 350} {
		r := &Receiver{}
		r.Delay(ms)
		r.Volume(100)
		r.Channel(1)
		now := time.Now().UnixMilli() + 40
		d := timeline{rate: 48000, channels: 2, receiver: r, next: now * 48, live: true}
		for i := 0; i < 12; i++ {
			pcm := make([]byte, LiveBytes)
			pcm[1] = 64
			d.queue = append(d.queue, Packet{At: now + int64(i*10), PCM: pcm})
		}
		buf := make([]float32, 960)
		d.Read(buf)
		if ms > 0 {
			if len(d.queue) != 12 {
				t.Fatal("lost buffered audio")
			}
			continue
		}
		if r.rendered.Load() != 480 || buf[0] != .5 || buf[1] != .5 {
			t.Fatal(ms, r.rendered.Load())
		}
	}
}
func TestRejectWrongPin(t *testing.T) {
	h := New()
	srv := httptest.NewTLSServer(h)
	defer srv.Close()
	r := &Receiver{done: make(chan struct{}), pin: "wrong"}
	r.listen(context.Background(), srv.URL)
	if p, _ := h.Peers(); p.Code != "" {
		t.Fatal("pairing before authentication")
	}
	for _, a := range []string{"192.168.1.1", "http://192.168.1.1#0123456789abcdef01234567"} {
		if _, e := Join(a); e == nil {
			t.Fatal(a)
		}
	}
}

func TestStalledStreamWithResponsiveControl(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/stream" {
			w.(http.Flusher).Flush()
			<-req.Context().Done()
			return
		}
		json.NewEncoder(w).Encode(Packet{Epoch: 1, Mode: "live", Now: time.Now().UnixMilli(), Seq: 2})
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := &Receiver{}
	r.stream(ctx, srv.URL, "", 1, &clockFilter{}, &playback{}, srv.Client())
	if ctx.Err() != nil || r.State() != Reconnecting {
		t.Fatal("stalled audio not recovered")
	}
}
func TestTLSOnly(t *testing.T) {
	h := New()
	h.URL = "https://example.com"
	if call(h, "/join", "").Code != 403 {
		t.Fatal("plaintext accepted")
	}
	cfg, pin, e := identity("127.0.0.1")
	if e != nil || len(pin) != 24 || cfg.MinVersion != 0x304 {
		t.Fatal("invalid TLS setup", e)
	}
}
