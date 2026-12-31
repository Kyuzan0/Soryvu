package lan

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestHostFileBounds(t *testing.T) {
	h := New()
	pcm := make([]byte, 480*4)
	// Must not panic on invalid rate/channels or negative offset.
	h.File(pcm, 0, 2, time.Now(), 0)
	h.File(pcm, 48000, 0, time.Now(), 0)
	h.File(pcm, 48000, 3, time.Now(), 0)
	if h.mode != "idle" {
		t.Fatalf("expected invalid File calls to keep mode idle, got %q", h.mode)
	}
	h.File(pcm, 48000, 2, time.Now(), -2*time.Second)
	if h.mode != "file" || h.offset != 0 || len(h.pcm) != len(pcm) {
		t.Fatalf("expected negative offset clamped to 0, got mode=%q offset=%v len=%d", h.mode, h.offset, len(h.pcm))
	}
}

func TestJoinPendingPerIPLimit(t *testing.T) {
	h := New()
	doJoin := func(remoteAddr string) int {
		req := httptest.NewRequest("POST", "https://127.0.0.1:4318/join", nil)
		req.Header.Set("X-Soryvu", "1")
		req.RemoteAddr = remoteAddr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	if code := doJoin("192.168.1.50:50001"); code != 200 {
		t.Fatalf("first join = %d, want 200", code)
	}
	if code := doJoin("192.168.1.50:50002"); code != 200 {
		t.Fatalf("second join = %d, want 200", code)
	}
	if code := doJoin("192.168.1.50:50003"); code != 429 {
		t.Fatalf("third pending join from same IP = %d, want 429", code)
	}
	// A different LAN device can still request to join.
	if code := doJoin("192.168.1.51:50004"); code != 200 {
		t.Fatalf("join from different IP = %d, want 200", code)
	}
}

func TestJoinNormalizesURLAndPin(t *testing.T) {
	r, err := Join("  HTTPS://192.168.1.10:4318/ # 0123456789ABCDEF01234567  ")
	if err != nil {
		t.Fatalf("expected normalized URL+pin to pass validation, got %v", err)
	}
	r.Close()
}
