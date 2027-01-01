package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"soryvu/internal/calibrate"
	"soryvu/internal/devices"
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

func TestApplySavedProfileWithoutSyncMode(t *testing.T) {
	dir := t.TempDir()
	calPath := filepath.Join(dir, "calibration.json")
	devPath := filepath.Join(dir, "devices.json")
	const peerID = "0123456789abcdef01234567"

	a := newApp()
	a.cal.storePath = calPath
	a.speakers.storePath = devPath
	a.speakers.store = &devices.Store{}
	a.cal.store = &calibrate.ProfileStore{}
	prof := a.cal.store.SaveNamed(calibrate.Profile{
		Name:         "Harian",
		PCOutputID:   "", // empty avoids host-specific audio device mismatch in CI/test
		SampleRate:   calibrate.Rate,
		TrimsMS:      map[string]int{calibrate.DefaultPCID: -40, peerID: 130},
		Channels:     map[string]int{calibrate.DefaultPCID: lan.ChannelStereo, peerID: lan.ChannelLeft},
		DeviceNames:  map[string]string{peerID: "I2216"},
		VerifiedAt:   time.Now(),
		NeedsConfirm: false,
	})
	a.cal.syncProfileState(true)

	// Host and Sinkron mode are BOTH off -> applySavedProfile must still prepare PC trim & persist channels.
	a.h = nil
	a.monitorOn.Set(false)
	a.applySavedProfile()
	if int(a.monitorDelay.Peek()) != -40 {
		t.Fatalf("expected monitorDelay=-40, got %v", a.monitorDelay.Peek())
	}
	reloaded, warn := devices.LoadSafe(devPath)
	if warn != "" {
		t.Fatalf("unexpected devices warning: %s", warn)
	}
	gotDev, ok := reloaded.Get(peerID)
	if !ok || gotDev.LastChannel != lan.ChannelLeft {
		t.Fatalf("expected persisted peer channel Left, got ok=%v %+v", ok, gotDev)
	}
	if a.cal.statusKind.Peek() != "success" {
		t.Fatalf("expected success status, got %q (%q)", a.cal.statusKind.Peek(), a.cal.status.Peek())
	}

	// Select rollback check when Save fails.
	a.cal.storePath = dir // directory causes Save() to fail
	other := a.cal.store.SaveNamed(calibrate.Profile{
		Name:       "Lain",
		PCOutputID: "other-pc",
		SampleRate: calibrate.Rate,
		TrimsMS:    map[string]int{calibrate.DefaultPCID: 0, peerID: 90},
		VerifiedAt: time.Now(),
	})
	a.cal.store.SetLastProfile(prof.ID)
	a.cal.syncProfileState(true)
	otherLabel := profileChoiceLabel(other)
	a.selectCalibrationProfile(otherLabel)
	if a.cal.store.LastProfileID != prof.ID {
		t.Fatalf("expected LastProfileID rollback to %s, got %s", prof.ID, a.cal.store.LastProfileID)
	}
}

func TestApplySavedProfileWithHostOutsideSyncMode(t *testing.T) {
	dir := t.TempDir()
	const peerID = "abcdef0123456789abcdef01"
	a := newApp()
	a.cal.storePath = filepath.Join(dir, "calibration.json")
	a.speakers.storePath = filepath.Join(dir, "devices.json")
	a.speakers.store = &devices.Store{}
	a.cal.store = &calibrate.ProfileStore{}
	a.cal.store.SaveNamed(calibrate.Profile{
		Name:        "Musik",
		PCOutputID:  "",
		SampleRate:  calibrate.Rate,
		TrimsMS:     map[string]int{calibrate.DefaultPCID: -30, peerID: 145},
		Channels:    map[string]int{peerID: lan.ChannelRight},
		DeviceNames: map[string]string{peerID: "Redmi Note 5"},
		VerifiedAt:  time.Now(),
	})
	a.cal.syncProfileState(true)

	a.h = lan.New()
	a.h.Idle()
	a.monitorOn.Set(false) // NOT in Sinkron PC + HP mode

	jReq := httptest.NewRequest("POST", "/join", nil)
	jReq.Header.Set("X-Soryvu", "1")
	jw := httptest.NewRecorder()
	a.h.ServeHTTP(jw, jReq)
	var j struct{ Key, Code string }
	_ = json.Unmarshal(jw.Body.Bytes(), &j)
	a.h.Decide(j.Code, true)
	hb, _ := json.Marshal(lan.CalHello{ID: peerID, Name: "Redmi Note 5", SupportsTrim: true})
	hReq := httptest.NewRequest("POST", "/calibrate/hello", bytes.NewReader(hb))
	hReq.Header.Set("X-Soryvu", "1")
	hReq.Header.Set("X-Session", j.Key)
	a.h.ServeHTTP(httptest.NewRecorder(), hReq)

	a.applySavedProfile()
	peers := a.h.ActivePeers()
	if len(peers) != 1 || !peers[0].CalActive || peers[0].CalTrimMS != 145 || peers[0].Channel != lan.ChannelRight {
		t.Fatalf("expected peer trim +145 ms and ChannelRight without sync mode, got %+v", peers)
	}
	if int(a.monitorDelay.Peek()) != -30 {
		t.Fatalf("expected prepared PC monitorDelay=-30, got %v", a.monitorDelay.Peek())
	}
}
