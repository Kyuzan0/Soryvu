package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"soryvu/internal/lan"
)

func TestMobilePreview(t *testing.T) {
	if os.Getenv("SORYVU_PREVIEW") != "1" {
		t.Skip("optional mobile UI preview")
	}
	save := func(name string, tt *ui.Tester) {
		t.Helper()
		if e := os.MkdirAll("../build", 0755); e != nil {
			t.Fatal(e)
		}
		f, e := os.Create(filepath.Join("../build", name))
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, tt.Image()); e != nil {
			t.Fatal(e)
		}
	}

	m := newMobile()
	m.palette.Set(0)
	m.prefsPath = ""
	tt := ui.NewTester(m.view, 390, 844)
	tt.Frame()
	save("preview_mobile_idle.png", tt)

	m.connected.Set(true)
	m.status.Set("Terhubung · Audio sistem")
	tt.Frame()
	save("preview_mobile_connected.png", tt)

	m.connected.Set(false)
	m.tab.Set(tabBroadcast)
	m.captureSupported.Set(true)
	m.hosting.Set(true)
	m.hostInfo.Set("https://192.168.2.103:4318\n#a3195936797e2f8c4fa1dc07\n1 speaker | 192.168.2.254 4821-9034")
	m.status.Set("Host siap untuk koneksi LAN")
	tt.Frame()
	save("preview_mobile_host.png", tt)
	m.tab.Set(tabSpeakers)
	m.activePeers.Set(&[]lan.PeerInfo{{Name: "Meja kerja", Channel: 1}, {Name: "Tablet", Channel: 2}})
	m.capturing.Set(true)
	tt.Frame()
	save("preview_mobile_speakers.png", tt)
	m.deviceName = "HP Studio"
	m.tab.Set(tabSettings)
	tt.Frame()
	save("preview_mobile_settings.png", tt)
	m.picker.Set(true)
	for range 60 {
		tt.Frame()
	}
	save("preview_mobile_picker.png", tt)
}
