package main

import (
	"errors"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"os"
	"soryvu/internal/devices"
	"soryvu/internal/lan"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("SORYVU_WINDOW_TEST") != "1" {
		os.Exit(m.Run())
	}
	ok := false
	time.AfterFunc(15*time.Second, func() { os.Exit(2) })
	run(func(w *mygo.Window, a *app) {
		// Exercise the real Windows message loop with non-stereo saved cards.
		a.speakers.storePath = ""
		a.speakers.store = &devices.Store{Devices: []devices.SavedDevice{
			{ID: "1111111111111111", Name: "Test A", LastChannel: lan.ChannelRight},
			{ID: "2222222222222222", Name: "Test B", LastChannel: lan.ChannelLeft},
		}}
		a.page.Set("speakers")
		time.AfterFunc(1300*time.Millisecond, func() {
			mygo.RunOnMain(func() {
				x, y := w.ContentSize()
				ok = w.IsVisible() && w.Title() == "Soryvu" && x > 0 && y > 0 &&
					len(a.speakers.offChSigs) == 2 && a.speakers.offlineVer.Peek() == 0
				w.Close()
			})
		})
	})
	if !ok {
		os.Exit(1)
	}
}
func TestControls(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 920, 680)
	click := func(name string) {
		t.Helper()
		if e := tt.Click(name); e != nil {
			t.Fatal(e)
		}
	}
	a.page.Set("player")
	tt.Frame()
	click("Putar / Jeda")
	if a.playing {
		t.Fatal("played empty track")
	}
	click("Audio uji")
	if a.song == nil || !tt.HasText("Pulsa uji · 12 detik") {
		t.Fatal(tt.Texts())
	}
	p := a.song.Player
	defer p.Close()
	a.volume.Set(.23)
	tt.Texts()
	if p.Volume() != .23 {
		t.Fatal("volume", p.Volume())
	}
	a.accept(nil, "bad", errors.New("bad"))
	if a.song.Player != p {
		t.Fatal("lost previous track")
	}
	a.outputError = func() error { return errors.New("no speaker") }
	a.volume.Set(0)
	tt.Texts()
	click("Putar / Jeda")
	a.update()
	if p.Playing() || a.playing {
		t.Fatal("advanced without output")
	}
	a.outputError = func() error { return nil }
	click("Putar / Jeda")
	if !p.Playing() {
		t.Fatal("retry failed")
	}
	click("Putar / Jeda")
	if p.Playing() {
		t.Fatal("not paused")
	}
	click("Putar / Jeda")
	click("Berhenti")
	if p.Playing() || p.Position() != 0 {
		t.Fatal("not rewound")
	}
}
func TestLANPair(t *testing.T) {
	if os.Getenv("SORYVU_PAIR_TEST") != "1" {
		t.Skip("temporary private LAN listener")
	}
	a := newApp()
	tt := ui.NewTester(a.view, 920, 680)
	click := func(name string) {
		t.Helper()
		if e := tt.Click(name); e != nil {
			t.Fatal(e)
		}
	}
	a.page.Set("player")
	tt.Frame()
	click("Audio uji")
	defer a.song.Player.Close()
	a.volume.Set(0)
	tt.Texts()
	a.page.Set("host")
	tt.Frame()
	if ip := os.Getenv("SORYVU_TEST_IP"); ip != "" {
		a.addr.Set(ip)
	}
	click("Mulai host")
	if a.h == nil {
		t.Fatal(a.line.Peek())
	}
	defer a.disconnect()
	b := newApp()
	b.volume.Set(0)
	b.remote.Set(a.h.URL + "#" + a.h.Pin)
	b.connect()
	if b.r == nil {
		t.Fatal(b.line.Peek())
	}
	defer b.disconnect()
	wait := func(predicate func() bool) {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			a.tick()
			b.tick()
			if predicate() {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatal(a.mode.Peek(), b.line.Peek())
	}
	wait(func() bool { return a.pending.Code != "" })
	tt.Frame()
	click("Izinkan")
	wait(func() bool { _, n := a.h.Peers(); return n == 1 })
	a.page.Set("player")
	tt.Frame()
	click("Putar / Jeda")
	wait(func() bool { return a.song.Player.Playing() && b.line.Peek() == "Terhubung · Streaming" })
	click("Putar / Jeda")
	wait(func() bool { return !a.song.Player.Playing() && b.line.Peek() == "Terhubung · Menunggu audio" })
	click("Berhenti")
	a.page.Set("host")
	tt.Frame()
	click("Putuskan")
	if a.h != nil {
		t.Fatal("host still running")
	}
}

func TestMonitorSurvivesLastPeer(t *testing.T) {
	a := newApp()
	a.h = lan.New()
	a.h.Live()
	a.monitor = &lan.Receiver{}
	stopped := false
	a.end = func() { stopped = true }
	a.tick()
	if stopped || a.monitor == nil {
		t.Fatal("monitor stopped")
	}
	a.disconnect()
	if !stopped {
		t.Fatal("explicit stop ignored")
	}
}

func TestDefaultLandingPageAndSidebar(t *testing.T) {
	a := newApp()
	if got := a.page.Get(); got != "host" {
		t.Fatalf("default page = %q, want %q", got, "host")
	}
	tt := ui.NewTester(a.view, 920, 680)
	texts := tt.Texts()
	indexOf := func(label string) int {
		for i, tx := range texts {
			if tx == label {
				return i
			}
		}
		t.Fatalf("label %q not found in %v", label, texts)
		return -1
	}
	iHost := indexOf("Host LAN")
	iSpeakers := indexOf("Speaker")
	iReceiver := indexOf("Speaker LAN")
	iPlayer := indexOf("Pemutar")
	iSettings := indexOf("Pengaturan")
	if !(iHost < iSpeakers && iSpeakers < iReceiver && iReceiver < iPlayer && iPlayer < iSettings) {
		t.Fatalf("unexpected sidebar order: host=%d speakers=%d receiver=%d player=%d settings=%d", iHost, iSpeakers, iReceiver, iPlayer, iSettings)
	}
	a.setPlaying(true)
	tt.Frame()
	if !containsText(tt.Texts(), "PLAY") {
		t.Fatalf("expected PLAY badge on Pemutar while playing, got %v", tt.Texts())
	}
	a.setPlaying(false)
	tt.Frame()
	if tt.HasText("PLAY") {
		t.Fatal("PLAY badge still visible after stop")
	}
	if tt.HasText("Volume monitor PC") {
		t.Fatal("monitor control visible without local playback")
	}
	a.monitorOn.Set(true)
	tt.Frame()
	if !tt.HasText("Volume monitor PC") {
		t.Fatal("missing monitor volume on host page")
	}
}

func containsText(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
