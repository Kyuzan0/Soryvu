package lan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type joinResp struct {
	Key      string
	Code     string
	Approved bool
}

func joinWithHeaders(h *Host, headers map[string]string) (int, joinResp) {
	req := httptest.NewRequest("POST", "/join", nil)
	req.Header.Set("X-Soryvu", "1")
	for k, v := range headers {
		req.Header.Set(k, v)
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

func fetchToken(h *Host, key string) (int, ReconnectGrant) {
	req := httptest.NewRequest("POST", "/reconnect/token", nil)
	req.Header.Set("X-Soryvu", "1")
	req.Header.Set("X-Session", key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var g ReconnectGrant
	_ = json.Unmarshal(w.Body.Bytes(), &g)
	return w.Code, g
}

func TestReconnectTokenLifecycleFixedTTLAndRevoke(t *testing.T) {
	h := New()
	h.Idle()

	// First join requires manual approval; token endpoint is forbidden while pending.
	code, j := joinWithHeaders(h, nil)
	if code != 200 || j.Approved {
		t.Fatalf("first join = (%d, %+v), want (200, Approved:false)", code, j)
	}
	if status, _ := fetchToken(h, j.Key); status != http.StatusForbidden {
		t.Fatalf("pending /reconnect/token = %d, want 403", status)
	}

	// Approve BEFORE /calibrate/hello arrives (race check).
	h.Decide(j.Code, true)
	status, grant := fetchToken(h, j.Key)
	if status != http.StatusOK || len(grant.Token) != reconnectTokenLen {
		t.Fatalf("first /reconnect/token = (%d, %+v), want (200, len=%d)", status, grant, reconnectTokenLen)
	}
	// Token is issued exactly once.
	if status2, _ := fetchToken(h, j.Key); status2 != http.StatusNoContent {
		t.Fatalf("second /reconnect/token = %d, want 204", status2)
	}

	// Host stores only SHA-256 digest, never raw token string.
	digest := sha256.Sum256([]byte(grant.Token))
	h.mu.Lock()
	origExp := h.trusted[digest].expiresAt
	h.mu.Unlock()
	if origExp.IsZero() {
		t.Fatal("expected SHA-256 digest entry in h.trusted")
	}

	// Device ID alone MUST NOT grant automatic access (spoofing regression test).
	const spoofID = "0123456789abcdef01234567"
	if sendHello(h, j.Key, CalHello{ID: spoofID, Name: "I2216", RouteID: "speaker", SupportsTrim: true}) != 200 {
		t.Fatal("calibrate/hello failed")
	}
	if !h.SetPeerChannel(j.Code, ChannelRight) {
		t.Fatal("SetPeerChannel failed")
	}
	if _, spoofResp := joinWithHeaders(h, map[string]string{"X-Device-Id": spoofID}); spoofResp.Approved {
		t.Fatal("X-Device-Id alone must never auto-approve")
	}

	// Leave and reconnect using the host-issued token -> auto-approves and restores metadata.
	if w := call(h, "/leave", j.Key); w.Code != 204 {
		t.Fatalf("/leave = %d, want 204", w.Code)
	}
	code, j2 := joinWithHeaders(h, map[string]string{"X-Reconnect-Token": grant.Token})
	if code != 200 || !j2.Approved {
		t.Fatalf("reconnect with token = (%d, %+v), want (200, Approved:true)", code, j2)
	}
	if w := call(h, "/frame", j2.Key); w.Code != 200 {
		t.Fatalf("reconnected /frame = %d, want 200", w.Code)
	}
	peers := h.ActivePeers()
	if len(peers) != 1 || peers[0].Name != "I2216" || peers[0].RouteID != "speaker" || peers[0].Channel != ChannelRight {
		t.Fatalf("restored peer mismatch: %+v", peers)
	}

	// Fixed TTL MUST NOT be extended by leave, reconnect, hello, or channel changes.
	_ = sendHello(h, j2.Key, CalHello{ID: spoofID, Name: "I2216-Renamed", RouteID: "bt", SupportsTrim: true})
	_ = h.SetPeerChannel(j2.Code, ChannelLeft)
	// SwapChannels must also update trusted metadata so L/R survives reconnect.
	if swapped := h.SwapChannels(); swapped != 1 {
		t.Fatalf("SwapChannels() = %d, want 1", swapped)
	}
	h.mu.Lock()
	afterExp := h.trusted[digest].expiresAt
	afterCh := h.trusted[digest].channel
	h.mu.Unlock()
	if !afterExp.Equal(origExp) {
		t.Fatalf("fixed expiry shifted: got %v, want %v", afterExp, origExp)
	}
	if afterCh != ChannelRight {
		t.Fatalf("trusted channel after SwapChannels = %d, want %d", afterCh, ChannelRight)
	}

	// Overlapping reconnect replaces old active peer so no duplicate card appears.
	code, j3 := joinWithHeaders(h, map[string]string{"X-Reconnect-Token": grant.Token})
	if code != 200 || !j3.Approved {
		t.Fatalf("overlapping reconnect = (%d, %+v), want (200, Approved:true)", code, j3)
	}
	if len(h.ActivePeers()) != 1 {
		t.Fatalf("expected 1 active peer after overlap, got %d", len(h.ActivePeers()))
	}

	// ForgetPeer immediately disconnects active session AND invalidates the token.
	if !h.ForgetPeer(j3.Code) {
		t.Fatal("ForgetPeer returned false")
	}
	if w := call(h, "/frame", j3.Key); w.Code != 403 {
		t.Fatalf("forgotten peer /frame = %d, want 403", w.Code)
	}
	if _, j4 := joinWithHeaders(h, map[string]string{"X-Reconnect-Token": grant.Token}); j4.Approved {
		t.Fatal("forgotten token must not auto-approve")
	}
}

func TestReconnectTokenExpiresExactlyAfter24hAndInvalidTokensRateLimited(t *testing.T) {
	h := New()
	h.Idle()

	_, j := joinWithHeaders(h, nil)
	h.Decide(j.Code, true)
	_, grant := fetchToken(h, j.Key)
	call(h, "/leave", j.Key)

	// Force cleanup past fixed TrustTTL -> token must be gone.
	h.mu.Lock()
	h.cleanup(time.Now().Add(TrustTTL + time.Second))
	h.mu.Unlock()
	if _, j2 := joinWithHeaders(h, map[string]string{"X-Reconnect-Token": grant.Token}); j2.Approved {
		t.Fatal("expired token must not auto-approve")
	}

	// Pending limit (2 per IP) still applies to bogus/expired tokens.
	if code, _ := joinWithHeaders(h, map[string]string{"X-Reconnect-Token": strings.Repeat("a", reconnectTokenLen)}); code != 200 {
		t.Fatalf("2nd pending join = %d, want 200", code)
	}
	if code, _ := joinWithHeaders(h, map[string]string{"X-Reconnect-Token": "short"}); code != 429 {
		t.Fatalf("3rd pending join = %d, want 429", code)
	}

	// Host.Close() clears all trusted tokens.
	h2 := New()
	h2.Idle()
	_, a := joinWithHeaders(h2, nil)
	h2.Decide(a.Code, true)
	_, g2 := fetchToken(h2, a.Key)
	h2.Close()
	h2.Idle()
	if _, a2 := joinWithHeaders(h2, map[string]string{"X-Reconnect-Token": g2.Token}); a2.Approved {
		t.Fatal("Host.Close() must clear trusted tokens")
	}
}

func TestReconnectCapEvictsOldest(t *testing.T) {
	h := New()
	base := time.Now()
	h.mu.Lock()
	for i := 0; i < maxTrusted+5; i++ {
		p := &Peer{Code: fmt.Sprintf("%08d", i), allowed: true}
		h.grantReconnectLocked(p, base.Add(time.Duration(i)*time.Second))
	}
	got := len(h.trusted)
	var minExp time.Time
	for _, tp := range h.trusted {
		if minExp.IsZero() || tp.expiresAt.Before(minExp) {
			minExp = tp.expiresAt
		}
	}
	h.mu.Unlock()
	if got != maxTrusted {
		t.Fatalf("len(trusted) = %d, want %d", got, maxTrusted)
	}
	wantMin := base.Add(5 * time.Second).Add(TrustTTL)
	if !minExp.Equal(wantMin) {
		t.Fatalf("oldest retained expiry = %v, want %v", minExp, wantMin)
	}
}

type memReconnectStore struct {
	mu     sync.Mutex
	tokens map[string]ReconnectGrant
}

func newMemReconnectStore() *memReconnectStore {
	return &memReconnectStore{tokens: make(map[string]ReconnectGrant)}
}

func (m *memReconnectStore) Load(pin string) (string, int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.tokens[pin]
	return g.Token, g.ExpiresMS
}

func (m *memReconnectStore) Save(pin, token string, expiresMS int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[pin] = ReconnectGrant{Token: token, ExpiresMS: expiresMS}
}

func (m *memReconnectStore) Clear(pin string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, pin)
}

func TestReceiverJoinWithOptionsReconnectAndRevoke(t *testing.T) {
	h, err := Listen("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	store := newMemReconnectStore()
	opts := JoinOptions{
		Identity: &CalHello{ID: "install-id-1234567890", Name: "Redmi Note 5", SupportsTrim: true},
		Store:    store,
	}
	addr := strings.TrimPrefix(h.URL, "https://") + "#" + h.Pin
	r, err := JoinWithOptions(addr, opts)
	if err != nil {
		t.Fatal(err)
	}
	waitFor := func(cond func() bool, msg string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		for !cond() {
			if ctx.Err() != nil {
				t.Fatal(msg)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	// Wait for pending peer and verify identity arrived immediately without startup race.
	var pending Peer
	waitFor(func() bool {
		pending, _ = h.Peers()
		return pending.Code != ""
	}, "pending peer did not appear")

	h.Decide(pending.Code, true)
	waitFor(func() bool {
		tok, exp := store.Load(h.Pin)
		return len(tok) == reconnectTokenLen && exp > time.Now().UnixMilli()
	}, "receiver did not persist reconnect token")

	waitFor(func() bool {
		peers := h.ActivePeers()
		return len(peers) == 1 && peers[0].Name == "Redmi Note 5"
	}, "identity hello did not arrive")

	r.Close()
	waitFor(r.Ended, "first receiver did not exit")

	// Second connection using persisted token must auto-approve without clicking Decide.
	r2, err := JoinWithOptions(addr, opts)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(func() bool {
		return r2.State() == Idle && len(h.ActivePeers()) == 1
	}, "receiver did not auto-reconnect")

	// ForgetPeer on host revokes active session AND clears receiver's stored token.
	peerCode := h.ActivePeers()[0].Code
	if !h.ForgetPeer(peerCode) {
		t.Fatal("ForgetPeer failed")
	}
	waitFor(func() bool {
		tok, _ := store.Load(h.Pin)
		return r2.Ended() && tok == ""
	}, "receiver did not clear revoked token on 403")
}
