package main

import (
	"bytes"
	"testing"

	"soryvu/assets"
	"soryvu/internal/lan"
)

func TestTrayState(t *testing.T) {
	a := newApp()
	if key, icon, _ := a.trayState(); key != "idle" || !bytes.Equal(icon, assets.TrayIdle) {
		t.Fatalf("idle state = (%q, len=%d)", key, len(icon))
	}

	a.playing = true
	if key, icon, _ := a.trayState(); key != "playing" || !bytes.Equal(icon, assets.TrayPlaying) {
		t.Fatalf("playing state = (%q, len=%d)", key, len(icon))
	}

	a.h = lan.New()
	if key, icon, _ := a.trayState(); key != "hosting" || !bytes.Equal(icon, assets.TrayHosting) {
		t.Fatalf("hosting state = (%q, len=%d)", key, len(icon))
	}

	a.r = &lan.Receiver{}
	if key, icon, _ := a.trayState(); key != "synced" || !bytes.Equal(icon, assets.TraySynced) {
		t.Fatalf("synced state = (%q, len=%d)", key, len(icon))
	}

	// Safe no-op when tray is nil (headless tests).
	a.syncTray()
}
