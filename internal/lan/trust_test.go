package lan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

type joinResp struct {
	Key      string
	Code     string
	Approved bool
}

func joinWithDevice(h *Host, deviceID string) (int, joinResp) {
	req := httptest.NewRequest("POST", "/join", nil)
	req.Header.Set("X-Soryvu", "1")
	if deviceID != "" {
		req.Header.Set("X-Device-Id", deviceID)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var j joinResp
	_ = json.Unmarshal(w.Body.Bytes(), &j)
	return w.Code, j
}

func sendHello(h *Host, key string, hello CalHello) int {
	b, _ := json.Marshal(hello)
	req := httptest.NewRequest("POST", "/calibrate/hello", bytes.NewReader(b))
	req.Header.Set("X-Soryvu", "1")
	req.Header.Set("X-Session", key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code
}

func TestTrustedReconnectAfterLeaveAndTimeout(t *testing.T) {
	const devID = "0123456789abcdef01234567" // 24 hex chars (matches device.id)
	h := New()
	h.Idle()

	// First join requires approval.
	code, j := joinWithDevice(h, devID)
	if code != 200 || j.Approved {
		t.Fatalf("first join = (%d, %+v), want (200, Approved:false)", code, j)
	}
	if w := call(h, "/frame", j.Key); w.Code != 202 {
		t.Fatalf("pending /frame = %d, want 202", w.Code)
	}

	// Simulate approving BEFORE /calibrate/hello arrives (race check).
	h.Decide(j.Code, true)
	if sendHello(h, j.Key, CalHello{ID: devID, Name: "I2216", RouteID: "speaker", SupportsTrim: true}) != 200 {
		t.Fatal("calibrate/hello failed")
	}
	if !h.SetPeerChannel(j.Code, ChannelLeft) {
		t.Fatal("SetPeerChannel failed")
	}

	// Leave and reconnect immediately -> must auto-approve and restore metadata.
	if w := call(h, "/leave", j.Key); w.Code != 204 {
		t.Fatalf("/leave = %d, want 204", w.Code)
	}
	code, j2 := joinWithDevice(h, devID)
	if code != 200 || !j2.Approved {
		t.Fatalf("reconnect after leave = (%d, %+v), want (200, Approved:true)", code, j2)
	}
	if w := call(h, "/frame", j2.Key); w.Code != 200 {
		t.Fatalf("reconnected /frame = %d, want 200", w.Code)
	}
	peers := h.ActivePeers()
	if len(peers) != 1 || peers[0].Name != "I2216" || peers[0].RouteID != "speaker" || peers[0].Channel != ChannelLeft {
		t.Fatalf("restored peer mismatch: %+v", peers)
	}

	// Timeout (13s) removes active session but keeps 24h trust.
	h.mu.Lock()
	h.cleanup(time.Now().Add(13 * time.Second))
	h.mu.Unlock()
	if w := call(h, "/frame", j2.Key); w.Code != 403 {
		t.Fatalf("expired session /frame = %d, want 403", w.Code)
	}
	code, j3 := joinWithDevice(h, devID)
	if code != 200 || !j3.Approved {
		t.Fatalf("reconnect after timeout = (%d, %+v), want (200, Approved:true)", code, j3)
	}

	// Reconnecting while old active session still exists replaces stale entry (no duplicate card).
	code, j4 := joinWithDevice(h, devID)
	if code != 200 || !j4.Approved {
		t.Fatalf("overlapping reconnect = (%d, %+v), want (200, Approved:true)", code, j4)
	}
	if len(h.ActivePeers()) != 1 {
		t.Fatalf("expected 1 active peer after overlapping reconnect, got %d", len(h.ActivePeers()))
	}

	// After TrustTTL (24h+), approval is required again.
	h.mu.Lock()
	h.cleanup(time.Now().Add(TrustTTL + time.Minute))
	h.mu.Unlock()
	code, j5 := joinWithDevice(h, devID)
	if code != 200 || j5.Approved {
		t.Fatalf("reconnect after 24h = (%d, %+v), want (200, Approved:false)", code, j5)
	}
}

func TestRejectedShortIDAndCloseNotTrusted(t *testing.T) {
	h := New()
	h.Idle()

	// Rejected device is never remembered.
	const rejID = "abcdef0123456789abcdef01"
	_, j := joinWithDevice(h, rejID)
	h.Decide(j.Code, false)
	_, j2 := joinWithDevice(h, rejID)
	if j2.Approved {
		t.Fatal("rejected device must not be auto-approved")
	}

	// Short device ID (< 16 chars) is never remembered.
	_, s := joinWithDevice(h, "short-id")
	h.Decide(s.Code, true)
	call(h, "/leave", s.Key)
	_, s2 := joinWithDevice(h, "short-id")
	if s2.Approved {
		t.Fatal("short device ID must not be auto-approved")
	}

	// Host.Close() clears trusted devices.
	const okID = "11223344556677889900aabb"
	_, a := joinWithDevice(h, okID)
	h.Decide(a.Code, true)
	h.Close()
	h.Idle()
	_, a2 := joinWithDevice(h, okID)
	if a2.Approved {
		t.Fatal("Host.Close() must clear trusted devices")
	}
}

func TestTrustedCapEvictsOldest(t *testing.T) {
	h := New()
	base := time.Now()
	h.mu.Lock()
	for i := 0; i < maxTrusted+5; i++ {
		id := fmt.Sprintf("device-%018d", i)
		p := &Peer{Code: fmt.Sprintf("%08d", i), InstallID: id, allowed: true}
		h.rememberTrustedLocked(p, base.Add(time.Duration(i)*time.Second))
	}
	got := len(h.trusted)
	_, hasOldest := h.trusted[fmt.Sprintf("device-%018d", 0)]
	_, hasNewest := h.trusted[fmt.Sprintf("device-%018d", maxTrusted+4)]
	h.mu.Unlock()
	if got != maxTrusted {
		t.Fatalf("len(trusted) = %d, want %d", got, maxTrusted)
	}
	if hasOldest || !hasNewest {
		t.Fatalf("expected oldest evicted and newest kept (oldest=%v newest=%v)", hasOldest, hasNewest)
	}
}
