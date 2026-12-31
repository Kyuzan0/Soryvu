package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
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
	tt := ui.NewTester(m.view, 390, 844)
	tt.Frame()
	save("preview_mobile_idle.png", tt)

	m.connected.Set(true)
	m.status.Set("Terhubung · Audio sistem")
	tt.Frame()
	save("preview_mobile_connected.png", tt)

	m.connected.Set(false)
	m.hosting.Set(true)
	m.hostInfo.Set("https://192.168.2.103:4318\n#a3195936797e2f8c4fa1dc07\n1 speaker | 192.168.2.254 4821-9034")
	m.status.Set("Menyiarkan WAV")
	tt.Frame()
	save("preview_mobile_host.png", tt)
}
