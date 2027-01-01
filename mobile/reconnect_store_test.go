package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestFileReconnectStoreSaveLoadClearAndExpire(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reconnect.json")
	s := newFileReconnectStoreAt(path)
	pin := "abcdef0123456789abcdef01"
	tok := "0123456789abcdef0123456789abcdef0123456789abcdef"
	exp := time.Now().Add(time.Hour).UnixMilli()

	s.Save(pin, tok, exp)

	// Reload from disk to confirm real persistence across app restarts.
	s2 := newFileReconnectStoreAt(path)
	gotTok, gotExp := s2.Load(pin)
	if gotTok != tok || gotExp != exp {
		t.Fatalf("reloaded token = (%q, %d), want (%q, %d)", gotTok, gotExp, tok, exp)
	}

	s2.Clear(pin)
	if tok2, _ := newFileReconnectStoreAt(path).Load(pin); tok2 != "" {
		t.Fatalf("expected cleared token on disk, got %q", tok2)
	}

	// Expired entry is ignored and pruned.
	s2.entries[pin] = savedReconnect{Token: tok, ExpiresMS: time.Now().Add(-time.Minute).UnixMilli()}
	if tok3, _ := s2.Load(pin); tok3 != "" {
		t.Fatalf("expected expired token pruned, got %q", tok3)
	}
	if _, ok := s2.entries[pin]; ok {
		t.Fatal("expected expired entry deleted from map")
	}
}
