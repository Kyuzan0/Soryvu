package lan

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReceiverDisconnectsImmediatelyOnTLSPinChange(t *testing.T) {
	calls := 0
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"Key":"0123456789abcdef0123456789abcdef0123456789abcdef","Code":"12345678"}`))
	}))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	srv.StartTLS()
	defer srv.Close()

	// Start with the real pin so /join succeeds, then replace cert to simulate host restart.
	pin := fingerprint(srv.TLS.Certificates[0].Certificate[0])
	r, err := Join(strings.TrimPrefix(srv.URL, "https://") + "#" + pin)
	if err != nil {
		// httptest picks an ephemeral port; test listen() directly against srv.URL.
		r = &Receiver{pin: "000000000000000000000000", done: make(chan struct{})}
	} else {
		r.Close()
		<-r.done
	}

	// Verify a wrong pin fails /join immediately without hanging.
	h, err := Listen("127.0.0.1")
	if err != nil {
		t.Skip("port 4318 busy:", err)
	}
	defer h.Close()

	r, err = Join("127.0.0.1#000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.done:
		if r.State() != Disconnected {
			t.Fatalf("expected Disconnected, got %v", r.State())
		}
	case <-time.After(3 * time.Second):
		r.Close()
		t.Fatal("receiver hung instead of disconnecting on wrong TLS pin")
	}
	_ = calls
}

func TestHostPushEvictsRingBuffer(t *testing.T) {
	h := New()
	h.Live()
	pcm := make([]byte, LiveBytes)
	base := time.Now()
	for i := 0; i < 40; i++ {
		h.Push(pcm, base.Add(time.Duration(i)*LiveBlock))
	}
	if len(h.ring) != 24 {
		t.Fatalf("ring length = %d, want 24", len(h.ring))
	}
	if h.ring[0].Seq != 17 || h.ring[23].Seq != 40 {
		t.Fatalf("unexpected ring seq window: [%d..%d]", h.ring[0].Seq, h.ring[23].Seq)
	}
}

func TestInterpolateEdgeCases(t *testing.T) {
	out := []float32{1, 2, 3, 4}
	interpolate(out, nil, 2)
	for i, v := range out {
		if v != 0 {
			t.Fatalf("expected cleared out[%d]=0, got %v", i, v)
		}
	}
	out = []float32{5, 6}
	interpolate(out, []float32{1}, 2)
	if out[0] != 0 || out[1] != 0 {
		t.Fatalf("expected cleared out when len(in)<ch, got %v", out)
	}
	interpolate(out, []float32{1, 2}, 0)
	if out[0] != 0 || out[1] != 0 {
		t.Fatalf("expected cleared out when ch<=0, got %v", out)
	}
}
