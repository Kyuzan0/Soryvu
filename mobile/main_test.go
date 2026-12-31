package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/backgroundaudio"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/lan"
	"testing"
)

func TestInvalidAddress(t *testing.T) {
	m := newMobile()
	tester := ui.NewTester(m.view, 390, 700)
	m.address.Set("203.0.113.1#0123456789abcdef01234567")
	if e := tester.Click("Gabung"); e != nil {
		t.Fatal(e)
	}
	if m.receiver != nil || !tester.HasText("Masukkan IP privat host") {
		t.Fatal(tester.Texts())
	}
}

func TestMediaInterruption(t *testing.T) {
	// An unstarted receiver is enough to test media policy without a network or mixer.
	m := newMobile()
	r := &lan.Receiver{}
	m.receiver = r
	m.event(backgroundaudio.Event{Kind: backgroundaudio.FocusLostTransient})
	if !r.Paused() {
		t.Fatal("interruption did not pause")
	}
	m.command(mygo.MediaPause)
	m.event(backgroundaudio.Event{Kind: backgroundaudio.FocusGained})
	if !r.Paused() {
		t.Fatal("focus gain overrode user pause")
	}
	m.command(mygo.MediaPlay)
	if r.Paused() {
		t.Fatal("user could not resume")
	}
	m.event(backgroundaudio.Event{Kind: backgroundaudio.OutputRemoved})
	if !r.Paused() {
		t.Fatal("unplugged output did not pause")
	}
}

func TestMediaState(t *testing.T) {
	for _, s := range []lan.State{lan.Receiving, lan.Idle, lan.Receiving, lan.Reconnecting, lan.Disconnected} {
		if (mediaState(s, false) == mygo.PlaybackPlaying) != (s == lan.Receiving) || mediaState(s, true) != mygo.PlaybackPaused {
			t.Fatal(s)
		}
	}
}

func TestManualSearch(t *testing.T) {
	m := newMobile()
	v := ui.NewTester(m.view, 390, 700)
	if m.searching.Peek() || !v.HasText("Cari host") {
		t.Fatal(v.Texts())
	}
	m.address.Set("manual")
	list := []lan.Candidate{{IP: "192.168.1.3", Pin: "0123456789abcdef01234567"}}
	m.finishSearch(m.searchID, list, nil)
	if !v.HasText("Cocok, gabung 192.168.1.3") || m.receiver != nil || m.address.Peek() != "manual" {
		t.Fatal(v.Texts())
	}
	id := m.searchID
	m.clearSearch()
	m.finishSearch(id, list, nil)
	if v.HasText(list[0].Pin) {
		t.Fatal("stale result")
	}
}
