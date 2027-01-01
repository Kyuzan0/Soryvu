package main

import (
	"path/filepath"
	"testing"
)

func TestMobilePrefsRoundTripAndBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mobile-prefs.json")
	saveMobilePrefs(path, mobilePrefs{Volume: 0.75, Trim: 120, Channel: 2})
	got := loadMobilePrefs(path)
	if got.Volume != 0.75 || got.Trim != 120 || got.Channel != 2 {
		t.Fatalf("loaded prefs mismatch: %+v", got)
	}
	// Out-of-range values fall back safely to defaults.
	saveMobilePrefs(path, mobilePrefs{Volume: 5, Trim: 999, Channel: 9})
	safe := loadMobilePrefs(path)
	if safe.Volume != 0.5 || safe.Trim != 0 || safe.Channel != 0 {
		t.Fatalf("expected safe defaults for invalid prefs, got %+v", safe)
	}
}
