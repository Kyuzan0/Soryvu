package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func savePreview(t *testing.T, name string, tt *ui.Tester) {
	t.Helper()
	if e := os.MkdirAll("build", 0755); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(filepath.Join("build", name))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, tt.Image()); e != nil {
		t.Fatal(e)
	}
}

func TestPreview(t *testing.T) {
	if os.Getenv("SORYVU_PREVIEW") != "1" {
		t.Skip("optional UI preview")
	}
	a := newApp()
	tt := ui.NewTester(a.view, 920, 680)
	if e := tt.Click("Pemutar"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	if e := tt.Click("Audio uji"); e != nil {
		t.Fatal(e)
	}
	defer a.song.Player.Close()
	savePreview(t, "preview_player.png", tt)

	a.page.Set("host")
	a.hosting.Set(true)
	a.hasPending.Set(true)
	a.role.Set("host")
	a.peerCount.Set(2)
	a.mode.Set("HOST / 2 SPEAKER")
	a.link.Set("https://192.168.2.254:4318#a3195936797e2f8c4fa1dc07")
	a.request.Set("192.168.2.103  ·  4821-9034")
	a.setLine("success", "Host aktif. Buka tautan di ponsel lalu cocokkan kode sebelum menerima.")
	tt.Frame()
	savePreview(t, "preview_host.png", tt)

	a.page.Set("receiver")
	tt.Frame()
	savePreview(t, "preview_receiver.png", tt)

	a.page.Set("settings")
	a.updates.PreviewNote("warning", "Akses GitHub dibatasi. Coba lagi nanti.")
	tt.Frame()
	savePreview(t, "preview_settings.png", tt)

	a.updates.PreviewPrompt("0.5.2", 5559091, "## Soryvu v0.5.2\n\n### Perbaikan\n- **Auto-disconnect:** klien otomatis putus saat host mati atau dimulai ulang.\n- **Modal in-app:** tampilan seragam untuk Windows dan Android.\n- **Stabilitas:** perbaikan ring buffer, `interpolate()`, dan batas unggahan.")
	tt.Frame()
	savePreview(t, "preview_update_modal.png", tt)

	a.updates.PreviewInstall()
	tt.Frame()
	savePreview(t, "preview_update_install.png", tt)
}

func TestLANPreview(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 920, 680)

	a.page.Set("host")
	tt.Frame()
	if !tt.HasText("Mulai host") {
		t.Fatal(tt.Texts())
	}

	a.page.Set("receiver")
	tt.Frame()
	if !tt.HasText("Gabung") {
		t.Fatal(tt.Texts())
	}
	if e := tt.Click("Gabung"); e != nil {
		t.Fatal(e)
	}
	if a.r != nil {
		t.Fatal("empty IP accepted")
	}

	a.page.Set("settings")
	tt.Frame()
	if !tt.HasText("Pengaturan") {
		t.Fatal(tt.Texts())
	}

	a.page.Set("player")
	tt.Frame()
	if !tt.HasText("Pilih WAV") {
		t.Fatal(tt.Texts())
	}
}
