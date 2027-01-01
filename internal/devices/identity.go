package devices

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// LoadOrCreateIdentity returns a stable 24-hex installation ID persisted in
// Soryvu/device.id along with a readable hostname fallback.
func LoadOrCreateIdentity(fallbackName string) (id, name string) {
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" && !strings.EqualFold(strings.TrimSpace(host), "localhost") {
		name = strings.TrimSpace(host)
	} else if strings.TrimSpace(fallbackName) != "" {
		name = strings.TrimSpace(fallbackName)
	} else {
		name = "Soryvu Speaker"
	}
	name = truncateUTF8(name, maxNameLen)
	dir, err := os.UserConfigDir()
	if err == nil {
		p := filepath.Join(dir, "Soryvu", "device.id")
		if data, err := os.ReadFile(p); err == nil {
			existing := strings.TrimSpace(string(data))
			if len(existing) >= minInstallIDLen && len(existing) <= maxIDLen {
				return existing, name
			}
		}
		var b [12]byte
		_, _ = rand.Read(b[:])
		id = hex.EncodeToString(b[:])
		_ = writeFileAtomic(p, []byte(id))
		return id, name
	}
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:]), name
}

type savedReconnect struct {
	Token     string `json:"token"`
	ExpiresMS int64  `json:"expiresMs"`
}

// FileReconnectStore persists host-issued reconnect tokens per pinned TLS
// fingerprint in Soryvu/reconnect.json (0600, atomic write).
type FileReconnectStore struct {
	mu      sync.Mutex
	path    string
	entries map[string]savedReconnect
}

// NewFileReconnectStore opens the default per-user reconnect token store.
func NewFileReconnectStore() *FileReconnectStore {
	dir, err := os.UserConfigDir()
	if err != nil {
		return &FileReconnectStore{entries: make(map[string]savedReconnect)}
	}
	return NewFileReconnectStoreAt(filepath.Join(dir, "Soryvu", "reconnect.json"))
}

// NewFileReconnectStoreAt opens a reconnect token store at path.
func NewFileReconnectStoreAt(path string) *FileReconnectStore {
	s := &FileReconnectStore{path: path, entries: make(map[string]savedReconnect)}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			var loaded map[string]savedReconnect
			if json.Unmarshal(data, &loaded) == nil && loaded != nil {
				s.entries = loaded
			}
		}
	}
	s.pruneLocked(time.Now().UnixMilli())
	return s
}

func (s *FileReconnectStore) pruneLocked(nowMS int64) bool {
	changed := false
	for pin, e := range s.entries {
		if e.Token == "" || e.ExpiresMS <= nowMS {
			delete(s.entries, pin)
			changed = true
		}
	}
	return changed
}

func (s *FileReconnectStore) writeLocked() {
	if s.path == "" {
		return
	}
	data, err := json.Marshal(s.entries)
	if err != nil {
		return
	}
	_ = writeFileAtomic(s.path, data)
}

func (s *FileReconnectStore) Load(pin string) (string, int64) {
	pin = strings.ToLower(strings.TrimSpace(pin))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pruneLocked(time.Now().UnixMilli()) {
		s.writeLocked()
	}
	e, ok := s.entries[pin]
	if !ok {
		return "", 0
	}
	return e.Token, e.ExpiresMS
}

func (s *FileReconnectStore) Save(pin, token string, expiresMS int64) {
	pin = strings.ToLower(strings.TrimSpace(pin))
	if pin == "" || token == "" || expiresMS <= time.Now().UnixMilli() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(time.Now().UnixMilli())
	s.entries[pin] = savedReconnect{Token: token, ExpiresMS: expiresMS}
	s.writeLocked()
}

func (s *FileReconnectStore) Clear(pin string) {
	pin = strings.ToLower(strings.TrimSpace(pin))
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[pin]; !ok {
		return
	}
	delete(s.entries, pin)
	s.writeLocked()
}
