package lan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// TrustTTL is the fixed absolute lifetime of a host-issued reconnect token
// measured from the moment the host approves the speaker. It is never extended
// by reconnects, disconnects, timeouts, or metadata updates.
const TrustTTL = 24 * time.Hour

const (
	maxTrusted        = 32
	reconnectTokenLen = 48 // 24 random bytes hex-encoded (192-bit CSPRNG secret)
)

// ReconnectGrant is returned once by POST /reconnect/token after host approval.
type ReconnectGrant struct {
	Token     string `json:"Token"`
	ExpiresMS int64  `json:"ExpiresMS"`
}

// ReconnectStore optionally persists host-issued reconnect tokens per pinned
// host TLS fingerprint on the receiver side.
type ReconnectStore interface {
	Load(pin string) (token string, expiresMS int64)
	Save(pin, token string, expiresMS int64)
	Clear(pin string)
}

type trustedPeer struct {
	name      string
	routeID   string
	channel   int
	expiresAt time.Time
}

func hashReconnectToken(raw string) ([32]byte, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if len(raw) != reconnectTokenLen {
		return [32]byte{}, false
	}
	if _, err := hex.DecodeString(raw); err != nil {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(raw)), true
}

func (h *Host) cleanupTrusted(now time.Time) {
	for k, tp := range h.trusted {
		if !now.Before(tp.expiresAt) {
			delete(h.trusted, k)
		}
	}
}

// grantReconnectLocked issues a fresh host-generated reconnect token with a
// fixed TrustTTL deadline measured from approval time. Only the SHA-256 digest
// is stored in h.trusted; the raw token is handed out once via /reconnect/token.
func (h *Host) grantReconnectLocked(p *Peer, now time.Time) {
	if p == nil || !p.allowed {
		return
	}
	if h.trusted == nil {
		h.trusted = make(map[[32]byte]trustedPeer)
	}
	h.cleanupTrusted(now)
	if len(h.trusted) >= maxTrusted {
		var oldestKey [32]byte
		var oldestExp time.Time
		first := true
		for k, tp := range h.trusted {
			if first || tp.expiresAt.Before(oldestExp) {
				oldestKey = k
				oldestExp = tp.expiresAt
				first = false
			}
		}
		if !first {
			delete(h.trusted, oldestKey)
		}
	}
	raw := token(reconnectTokenLen / 2)
	digest := sha256.Sum256([]byte(raw))
	h.trusted[digest] = trustedPeer{
		name:      p.Name,
		routeID:   p.RouteID,
		channel:   p.Channel & 3,
		expiresAt: now.Add(TrustTTL),
	}
	p.trustKey = digest
	p.hasTrust = true
	p.issueToken = raw
}

// updateTrustedMetaLocked keeps display name, route, and L/R channel synced
// across reconnects without ever extending the fixed expiry deadline.
func (h *Host) updateTrustedMetaLocked(p *Peer) {
	if p == nil || !p.hasTrust || h.trusted == nil {
		return
	}
	tp, ok := h.trusted[p.trustKey]
	if !ok {
		return
	}
	if p.Name != "" {
		tp.name = p.Name
	}
	if p.RouteID != "" {
		tp.routeID = p.RouteID
	}
	tp.channel = p.Channel & 3
	h.trusted[p.trustKey] = tp
}

// handleReconnectToken delivers the host-issued reconnect token exactly once
// to an approved peer over the pinned TLS 1.3 session.
func (h *Host) handleReconnectToken(w http.ResponseWriter, peer *Peer) {
	if !peer.allowed {
		h.mu.Unlock()
		w.WriteHeader(http.StatusForbidden)
		return
	}
	raw := peer.issueToken
	if raw == "" || !peer.hasTrust {
		h.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	tp, ok := h.trusted[peer.trustKey]
	peer.issueToken = ""
	h.mu.Unlock()
	if !ok || !time.Now().Before(tp.expiresAt) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_ = json.NewEncoder(w).Encode(ReconnectGrant{
		Token:     raw,
		ExpiresMS: tp.expiresAt.UnixMilli(),
	})
}

// ForgetPeer revokes a speaker's reconnect token immediately and disconnects
// any active session for that peer.
func (h *Host) ForgetPeer(code string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	var trustKey [32]byte
	hasTrust := false
	found := false
	for k, p := range h.peers {
		if p.Code == code {
			found = true
			if p.hasTrust {
				trustKey = p.trustKey
				hasTrust = true
			}
			delete(h.peers, k)
		}
	}
	if !found {
		return false
	}
	if hasTrust {
		delete(h.trusted, trustKey)
		for k, p := range h.peers {
			if p.hasTrust && p.trustKey == trustKey {
				delete(h.peers, k)
			}
		}
	}
	h.notify()
	return true
}

func (r *Receiver) fetchReconnectToken(ctx context.Context, client *http.Client, url, key string) {
	if r.reconnectStore == nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url+"/reconnect/token", bytes.NewReader(nil))
	if err != nil {
		return
	}
	req.Header.Set("X-Soryvu", "1")
	req.Header.Set("X-Session", key)
	res, err := client.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return
	}
	var grant ReconnectGrant
	if err := json.NewDecoder(io.LimitReader(res.Body, 512)).Decode(&grant); err != nil {
		return
	}
	if len(grant.Token) != reconnectTokenLen || grant.ExpiresMS <= time.Now().UnixMilli() {
		return
	}
	r.reconnectStore.Save(r.pin, strings.ToLower(grant.Token), grant.ExpiresMS)
}
