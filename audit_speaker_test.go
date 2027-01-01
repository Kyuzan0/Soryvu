package main

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"soryvu/internal/devices"
	"soryvu/internal/lan"
	"testing"
)

func TestAuditSpeaker(t *testing.T) {
	for _, hosting := range []bool{false, true} {
		for ch := 0; ch < 4; ch++ {
			t.Run(fmt.Sprintf("host=%t/channel=%d", hosting, ch), func(t *testing.T) { auditSpeaker(t, ch, hosting) })
		}
	}
}
func auditSpeaker(t *testing.T, ch int, hosting bool) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	a := newApp()
	su := a.speakers
	su.storePath = ""
	su.store = &devices.Store{}

	su.store.Devices = []devices.SavedDevice{{ID: "0123456789abcdef01234567", Name: "Test", Kind: "android", LastChannel: ch}}
	if hosting {
		a.h = lan.New()
		a.tick()
	}
	tt := ui.NewTester(a.view, 920, 680)
	if err := tt.Click("Speaker"); err != nil {
		t.Fatal("navigation failed")
	}
	tt.Frame()
	if !tt.HasText("Kanal default") {
		t.Fatal("not mounted")
	}
	if su.offlineVer.Peek() > 2 {
		t.Fatal("unexpected updates", su.offlineVer.Peek())
	}
	su.offChSigs["0123456789abcdef01234567"].Set((ch + 1) % 4)
	tt.Frame()
	if su.store.Devices[0].LastChannel != (ch+1)%4 {
		t.Fatal("edit lost")
	}
}
func TestAuditDisconnect(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp()
	a.speakers.storePath = filepath.Join(t.TempDir(), "devices.json")
	a.h = lan.New()
	a.tick()
	a.disconnect()
	a.tick()
	if len(a.speakers.entries) > 0 || len(a.speakers.appliedIDs) > 0 {
		t.Fatalf("stale entries=%d applied=%d offline=%d", len(a.speakers.entries), len(a.speakers.appliedIDs), len(a.speakers.offlineDevices()))
	}
}
func TestAuditActiveMount(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp()
	a.h = lan.New()
	a.hosting.Set(true)
	su := a.speakers
	su.storePath = filepath.Join(t.TempDir(), "devices.json")
	su.store.Devices = []devices.SavedDevice{{ID: devices.PCDeviceID, Name: "PC", Kind: "pc", LastChannel: 2}}
	a.monitor = &lan.Receiver{}
	a.syncSpeakers()
	tt := ui.NewTester(a.view, 920, 680)
	for i := 0; i < 3; i++ {
		if err := tt.Click("Speaker"); err != nil {
			t.Fatal("not found")
		}
		tt.Frame()
		a.page.Set("host")
		tt.Frame()
	}
	if !su.store.Devices[0].LastSeenAt.IsZero() {
		t.Error("opening tab updated lastSeen and wrote file")
	}
}
func TestAuditOfflineSaveError(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp()
	su := a.speakers
	su.storePath = t.TempDir()
	id := "0123456789abcdef01234567"
	su.store.Devices = []devices.SavedDevice{{ID: id, Name: "Test", Kind: "android"}}
	tt := ui.NewTester(a.view, 920, 680)
	a.page.Set("speakers")
	tt.Frame()
	sig := su.offChSigs[id]
	sig.Set(2)
	tt.Frame()
	if sig.Peek() != su.store.Devices[0].LastChannel {
		t.Errorf("UI=%d store=%d", sig.Peek(), su.store.Devices[0].LastChannel)
	}
}
func TestAuditOtherPages(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp()
	tt := ui.NewTester(a.view, 760, 540)
	for i := 0; i < 10; i++ {
		for _, page := range []string{"settings", "host", "receiver", "player", "speakers"} {
			a.page.Set(page)
			tt.Frame()
		}
	}
}
