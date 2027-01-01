package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"soryvu/internal/devices"
	"soryvu/internal/lan"
)

func TestSyncSpeakersAutoRestoresChannelAndAliasAcrossSessions(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "devices.json")
	store := &devices.Store{}
	const peerID = "0123456789abcdef01234567"
	_, err := store.Upsert(devices.SavedDevice{
		ID:          peerID,
		Name:        "I2216",
		Alias:       "Kiri Meja",
		Kind:        "android",
		LastChannel: lan.ChannelLeft,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(storePath); err != nil {
		t.Fatal(err)
	}

	a := newApp()
	a.speakers.store = store
	a.speakers.storePath = storePath
	a.h = lan.New()
	a.h.Idle()

	// Join, approve, and send identity hello.
	jReq := httptest.NewRequest("POST", "/join", nil)
	jReq.Header.Set("X-Soryvu", "1")
	jw := httptest.NewRecorder()
	a.h.ServeHTTP(jw, jReq)
	var j struct{ Key, Code string }
	if err := json.Unmarshal(jw.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	a.h.Decide(j.Code, true)
	hb, _ := json.Marshal(lan.CalHello{ID: peerID, Name: "I2216", SupportsTrim: true})
	hReq := httptest.NewRequest("POST", "/calibrate/hello", bytes.NewReader(hb))
	hReq.Header.Set("X-Soryvu", "1")
	hReq.Header.Set("X-Session", j.Key)
	hw := httptest.NewRecorder()
	a.h.ServeHTTP(hw, hReq)
	if hw.Code != 200 {
		t.Fatalf("hello code = %d, want 200", hw.Code)
	}

	// syncSpeakers must auto-apply saved LastChannel (Left) and display custom Alias.
	a.syncSpeakers()
	peers := a.h.ActivePeers()
	if len(peers) != 1 || peers[0].Channel != lan.ChannelLeft {
		t.Fatalf("expected restored ChannelLeft (%d), got %+v", lan.ChannelLeft, peers)
	}
	if len(a.speakers.entries) < 2 || a.speakers.entries[1].name != "Kiri Meja" {
		t.Fatalf("expected alias 'Kiri Meja', got %+v", a.speakers.entries)
	}

	// Changing speaker channel persists immediately to devices.json.
	a.setSpeakerChannel(a.speakers.entries[1], lan.ChannelRight)
	reloaded, warn := devices.LoadSafe(storePath)
	if warn != "" {
		t.Fatalf("unexpected warn: %s", warn)
	}
	got, ok := reloaded.Get(peerID)
	if !ok || got.LastChannel != lan.ChannelRight || got.Alias != "Kiri Meja" {
		t.Fatalf("expected persisted ChannelRight + preserved Alias, got ok=%v %+v", ok, got)
	}
}
