package assets

import (
	"bytes"
	"image/png"
	"io/fs"
	"strings"
	"testing"
)

func TestAllIconsParse(t *testing.T) {
	entries, err := fs.ReadDir(icons, "icons")
	if err != nil {
		t.Fatalf("read icons dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected embedded icons")
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".svg")
		if svg := Icon(name); svg == nil {
			t.Fatalf("Icon(%q) returned nil", name)
		}
	}
}

func TestTrayPNGsValid(t *testing.T) {
	for name, data := range map[string][]byte{
		"idle":    TrayIdle,
		"playing": TrayPlaying,
		"hosting": TrayHosting,
		"synced":  TraySynced,
	} {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("tray %s invalid PNG: %v", name, err)
		}
		if cfg.Width != 32 || cfg.Height != 32 {
			t.Fatalf("tray %s size = %dx%d, want 32x32", name, cfg.Width, cfg.Height)
		}
	}
}
