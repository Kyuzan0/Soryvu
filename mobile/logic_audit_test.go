package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLogicPartialPreferences(t *testing.T) {
	p := filepath.Join(t.TempDir(), "prefs.json")
	if err := os.WriteFile(p, []byte(`{"channel":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := loadMobilePrefs(p)
	if got.Channel != 1 || got.Volume != defaultMobilePrefs().Volume {
		t.Errorf("missing volume became %v", got.Volume)
	}
}
func TestLogicExplicitMute(t *testing.T) {
	p := filepath.Join(t.TempDir(), "prefs.json")
	saveMobilePrefs(p, mobilePrefs{Volume: 0, Channel: 2})
	if got := loadMobilePrefs(p); got.Volume != 0 || got.Channel != 2 {
		t.Fatal("explicit mute lost")
	}
}
