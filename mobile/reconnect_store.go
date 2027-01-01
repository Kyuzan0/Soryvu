package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type savedReconnect struct {
	Token     string `json:"token"`
	ExpiresMS int64  `json:"expiresMs"`
}

type fileReconnectStore struct {
	mu      sync.Mutex
	path    string
	entries map[string]savedReconnect
}

func newFileReconnectStoreAt(path string) *fileReconnectStore {
	s := &fileReconnectStore{path: path, entries: make(map[string]savedReconnect)}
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

func newFileReconnectStore() *fileReconnectStore {
	dir, err := os.UserConfigDir()
	if err != nil {
		return &fileReconnectStore{entries: make(map[string]savedReconnect)}
	}
	return newFileReconnectStoreAt(filepath.Join(dir, "Soryvu", "reconnect.json"))
}

func (s *fileReconnectStore) pruneLocked(nowMS int64) bool {
	changed := false
	for pin, e := range s.entries {
		if e.Token == "" || e.ExpiresMS <= nowMS {
			delete(s.entries, pin)
			changed = true
		}
	}
	return changed
}

func (s *fileReconnectStore) writeLocked() {
	if s.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return
	}
	data, err := json.Marshal(s.entries)
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, s.path)
}

func (s *fileReconnectStore) Load(pin string) (string, int64) {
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

func (s *fileReconnectStore) Save(pin, token string, expiresMS int64) {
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

func (s *fileReconnectStore) Clear(pin string) {
	pin = strings.ToLower(strings.TrimSpace(pin))
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[pin]; !ok {
		return
	}
	delete(s.entries, pin)
	s.writeLocked()
}
