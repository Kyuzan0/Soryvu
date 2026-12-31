package main

import (
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
)

func TestPreview(t *testing.T) {
	if os.Getenv("SORYVU_PREVIEW") != "1" {
		t.Skip("optional UI preview")
	}
	a := newApp()
	tt := ui.NewTester(a.view, 600, 560)
	if e := tt.Click("Audio uji"); e != nil {
		t.Fatal(e)
	}
	defer a.song.Player.Close()
	if e := os.MkdirAll("build", 0755); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create("build/preview.png")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, tt.Image()); e != nil {
		t.Fatal(e)
	}
}
func TestLANPreview(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 600, 580)
	if e := tt.Click("Pemutar / LAN"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("Mulai host") {
		t.Fatal(tt.Texts())
	}
	if os.Getenv("SORYVU_PREVIEW") == "1" {
		f, e := os.Create("build/lan.png")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, tt.Image()); e != nil {
			t.Fatal(e)
		}
	}
	if e := tt.Click("Gabung"); e != nil {
		t.Fatal(e)
	}
	if a.r != nil {
		t.Fatal("empty IP accepted")
	}
	if e := tt.Click("Pemutar / LAN"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("Pilih WAV") {
		t.Fatal(tt.Texts())
	}
}
