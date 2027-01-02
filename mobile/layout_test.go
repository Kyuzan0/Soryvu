package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"soryvu/internal/lan"
)

func TestMobileThemeNavigation(t *testing.T) {
	m := newMobile()
	m.prefsPath = filepath.Join(t.TempDir(), "prefs.json")
	m.palette.Set(0)
	v := ui.NewTester(m.view, 390, 844)
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		v.Frame()
	}
	click("Setelan")
	click("Midnight Violet")
	for i, p := range palettes {
		for range 45 {
			v.Frame()
		}
		click(p.name)
		if m.palette.Peek() != i {
			t.Fatalf("palette %s was not selected", p.name)
		}
	}
	for range 45 {
		v.Frame()
	}
	click("Selesai")
	for range 45 {
		v.Frame()
	}
	click("Siarkan")
	if !v.HasText("Buka host LAN") {
		t.Fatal("host controls missing")
	}
	click("Speaker")
	if !v.HasText("Buka Siarkan") {
		t.Fatal("empty state missing")
	}
	click("Terima")
	if !v.HasText("Cari host") {
		t.Fatal("search missing")
	}
	got := loadMobilePrefs(m.prefsPath)
	if got.Palette != "AMOLED Black" || got.Volume != m.volume.Peek() || got.Trim != m.trim.Peek() || got.Channel != m.channel.Peek() {
		t.Fatal("theme or audio preferences lost")
	}
	got.Palette = "unsupported"
	saveMobilePrefs(m.prefsPath, got)
	if paletteIndex(loadMobilePrefs(m.prefsPath).Palette) != 0 {
		t.Fatal("unknown palette should use default")
	}
}

func TestMobileLivePause(t *testing.T) {
	m := newMobile()
	m.host = &lan.Host{}
	m.hosting.Set(true)
	m.capturing.Set(true)
	m.resumeLive()
	defer m.stopAppCapture()
	first := m.capturePump
	m.liveSince = time.Now().Add(-3 * time.Second)
	m.toggleLive()
	m.tickVisuals()
	if !m.livePaused.Peek() || m.capturePump != nil || m.elapsed.Peek() != "00:03" {
		t.Fatal("pause did not detach pump or freeze timer")
	}
	m.toggleLive()
	if m.livePaused.Peek() || m.capturePump == nil || m.capturePump == first {
		t.Fatal("resume should use fresh pump")
	}
}

func TestMobileTrimBounds(t *testing.T) {
	m := newMobile()
	m.prefsPath = filepath.Join(t.TempDir(), "prefs.json")
	m.connected.Set(true)
	m.trim.Set(350)
	v := ui.NewTester(m.view, 390, 844)
	for _, tc := range []struct {
		label string
		want  float64
	}{{"+1 ms", 350}, {"−1 ms", 349}, {"Reset", 0}} {
		if err := v.Click(tc.label); err != nil || m.trim.Peek() != tc.want {
			t.Fatalf("trim %s: %v / %v", tc.label, m.trim.Peek(), err)
		}
	}
}
