package devices

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRoundTripAliasAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	s, warn := LoadSafe(path)
	if warn != "" || len(s.Devices) != 0 {
		t.Fatalf("expected empty store without warning, got len=%d warn=%q", len(s.Devices), warn)
	}

	d, err := s.Upsert(SavedDevice{
		ID:          "0123456789abcdef01234567",
		Name:        "I2216",
		Kind:        "android",
		LastIP:      "192.168.1.10",
		LastChannel: 1,
		LastTrimMS:  120,
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.DisplayName() != "I2216" {
		t.Fatalf("DisplayName = %q, want I2216", d.DisplayName())
	}
	if !s.SetAlias(d.ID, "Speaker Kiri Meja") {
		t.Fatal("SetAlias failed")
	}
	// Re-upserting without Alias must preserve the custom Alias.
	d2, err := s.Upsert(SavedDevice{
		ID:          d.ID,
		Name:        "I2216",
		LastIP:      "192.168.1.25",
		LastChannel: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if d2.Alias != "Speaker Kiri Meja" || d2.DisplayName() != "Speaker Kiri Meja" || d2.LastChannel != 2 {
		t.Fatalf("unexpected merged device: %+v", d2)
	}
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}

	loaded, warn := LoadSafe(path)
	if warn != "" || len(loaded.Devices) != 1 {
		t.Fatalf("reload failed: len=%d warn=%q", len(loaded.Devices), warn)
	}
	got, ok := loaded.Get(d.ID)
	if !ok || got.LastChannel != 2 || got.Alias != "Speaker Kiri Meja" || got.LastIP != "192.168.1.25" {
		t.Fatalf("reloaded mismatch: ok=%v got=%+v", ok, got)
	}

	// Reject invalid ID & trim.
	if _, err := s.Upsert(SavedDevice{ID: "short"}); !errors.Is(err, ErrInvalidDevice) {
		t.Fatalf("expected ErrInvalidDevice for short ID, got %v", err)
	}
	if _, err := s.Upsert(SavedDevice{ID: d.ID, LastTrimMS: 999}); !errors.Is(err, ErrInvalidDevice) {
		t.Fatalf("expected ErrInvalidDevice for out-of-range trim, got %v", err)
	}

	if !loaded.Delete(d.ID) || len(loaded.Devices) != 0 {
		t.Fatal("Delete failed")
	}
}

func TestStoreCorruptRecoveryAndCap(t *testing.T) {
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "devices.json")
	if err := os.WriteFile(corrupt, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, warn := LoadSafe(corrupt)
	if len(s.Devices) != 0 || warn == "" {
		t.Fatalf("expected recovery warning, got len=%d warn=%q", len(s.Devices), warn)
	}
	matches, _ := filepath.Glob(corrupt + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected corrupt backup file, got %v", matches)
	}

	// Invalid entry skipped cleanly.
	mixed := filepath.Join(dir, "mixed.json")
	raw := `{"devices":[{"id":"bad"},{"id":"11223344556677889900aabb","name":"Redmi","lastChannel":2}]}`
	if err := os.WriteFile(mixed, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	ms, warn := LoadSafe(mixed)
	if len(ms.Devices) != 1 || warn == "" || ms.Devices[0].LastChannel != 2 {
		t.Fatalf("expected 1 valid device + warning, got %+v warn=%q", ms, warn)
	}

	// Cap keeps PC plus newest devices up to MaxDevices.
	capped := &Store{}
	base := time.Now()
	_, _ = capped.Upsert(SavedDevice{ID: PCDeviceID, Name: "PC", LastSeenAt: base.Add(-100 * time.Hour)})
	for i := 0; i < MaxDevices+5; i++ {
		_, _ = capped.Upsert(SavedDevice{
			ID:         fmt.Sprintf("device-id-%012d", i),
			Name:       "Spk",
			LastSeenAt: base.Add(time.Duration(i) * time.Minute),
		})
	}
	if len(capped.Devices) != MaxDevices {
		t.Fatalf("len(Devices) = %d, want %d", len(capped.Devices), MaxDevices)
	}
	if _, ok := capped.Get(PCDeviceID); !ok {
		t.Fatal("PC device must never be evicted by cap")
	}
}

func TestFileReconnectStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reconnect.json")
	s := NewFileReconnectStoreAt(path)
	pin := "abcdef0123456789abcdef01"
	tok := "0123456789abcdef0123456789abcdef0123456789abcdef"
	exp := time.Now().Add(time.Hour).UnixMilli()
	s.Save(pin, tok, exp)

	gotTok, gotExp := NewFileReconnectStoreAt(path).Load(pin)
	if gotTok != tok || gotExp != exp {
		t.Fatalf("reloaded = (%q, %d), want (%q, %d)", gotTok, gotExp, tok, exp)
	}
	s.Clear(pin)
	if tok2, _ := NewFileReconnectStoreAt(path).Load(pin); tok2 != "" {
		t.Fatalf("expected cleared token, got %q", tok2)
	}
}
