package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"soryvu/internal/calibrate"
	"soryvu/internal/lan"
)

func TestProfileMatchesActiveStrict(t *testing.T) {
	prof := calibrate.Profile{
		PCOutputID: "pc-out-1",
		TrimsMS:    map[string]int{calibrate.DefaultPCID: -50, "id-a": 120, "id-b": 140},
	}
	peers := []lan.PeerInfo{
		{Code: "c1", InstallID: "id-a"},
		{Code: "c2", InstallID: "id-b"},
	}
	if !profileMatchesActive(prof, "pc-out-1", peers) {
		t.Fatal("expected exact match to succeed")
	}
	if profileMatchesActive(prof, "pc-out-2", peers) {
		t.Fatal("must reject mismatched PC output ID")
	}
	if profileMatchesActive(prof, "pc-out-1", peers[:1]) {
		t.Fatal("must reject partial peer list")
	}
	wrongPeers := []lan.PeerInfo{
		{Code: "c1", InstallID: "id-a"},
		{Code: "c3", InstallID: "id-c"},
	}
	if profileMatchesActive(prof, "pc-out-1", wrongPeers) {
		t.Fatal("must reject unknown peer")
	}
}

func TestSaveStoreWithRollbackRestoresOnError(t *testing.T) {
	// Using a directory path as storePath forces Save() to fail reliably.
	c := &calUI{
		store: &calibrate.ProfileStore{
			LastProfileID: "p1",
			Profiles: []calibrate.Profile{{
				ID:         "p1",
				Name:       "Asli",
				PCOutputID: "pc1",
				SampleRate: calibrate.Rate,
				TrimsMS:    map[string]int{calibrate.DefaultPCID: 0, "id-a": 50},
				VerifiedAt: time.Now(),
			}},
		},
		storePath: t.TempDir(),
	}
	err := c.saveStoreWithRollback(func() {
		c.store.SaveNamed(calibrate.Profile{
			Name:       "Baru",
			PCOutputID: "pc2",
			SampleRate: calibrate.Rate,
			TrimsMS:    map[string]int{calibrate.DefaultPCID: 0, "id-b": 60},
			VerifiedAt: time.Now(),
		})
	})
	if err == nil {
		t.Fatal("expected Save error when storePath is a directory")
	}
	if len(c.store.Profiles) != 1 || c.store.LastProfileID != "p1" || c.store.Profiles[0].Name != "Asli" {
		t.Fatalf("expected rollback to original store, got %+v", c.store)
	}
	// Suppress unused import check in case filepath is removed later.
	_ = filepath.Separator
}

func TestRevertTrimRestoresActivePeer(t *testing.T) {
	a := newApp()
	a.h = lan.New()
	a.h.Idle()

	// Join and approve a synthetic peer over Host.ServeHTTP.
	req := httptest.NewRequest("POST", "/join", nil)
	req.Header.Set("X-Soryvu", "1")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, req)
	var j struct{ Key, Code string }
	if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	a.h.Decide(j.Code, true)

	// Peer previously had an active calibration trim of +148 ms.
	a.cal.initialPeerActive = map[string]bool{j.Code: true}
	a.cal.initialTrims = map[string]int{j.Code: 148}
	hostCalDriver{a: a}.RevertTrim(j.Code, 148)
	peers := a.h.ActivePeers()
	if len(peers) != 1 || !peers[0].CalActive || peers[0].CalTrimMS != 148 {
		t.Fatalf("expected restored peer trim +148 ms, got %+v", peers)
	}

	// Inactive peer before calibration is cleared on RevertTrim.
	a.cal.initialPeerActive[j.Code] = false
	hostCalDriver{a: a}.RevertTrim(j.Code, 0)
	peers = a.h.ActivePeers()
	if len(peers) != 1 || peers[0].CalActive {
		t.Fatalf("expected cleared calibration for previously inactive peer, got %+v", peers)
	}
}
