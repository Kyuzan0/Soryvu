package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"soryvu/internal/calibrate"
	"soryvu/internal/lan"
	"testing"
	"time"
)

func logicApp(t *testing.T) *app {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp()
	a.h = lan.New()
	a.h.Idle()
	const id = "0123456789abcdef01234567"
	req := httptest.NewRequest("POST", "/join", nil)
	req.Header.Set("X-Soryvu", "1")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, req)
	var j struct{ Key, Code string }
	json.Unmarshal(w.Body.Bytes(), &j)
	a.h.Decide(j.Code, true)
	hb, _ := json.Marshal(lan.CalHello{ID: id, Name: "Test", SupportsTrim: true})
	hello := httptest.NewRequest("POST", "/calibrate/hello", bytes.NewReader(hb))
	hello.Header.Set("X-Soryvu", "1")
	hello.Header.Set("X-Session", j.Key)
	a.h.ServeHTTP(httptest.NewRecorder(), hello)
	a.syncSpeakers()
	dev := calibrate.MicDevice{ID: "test-output"}
	a.cal.store = &calibrate.ProfileStore{}
	a.cal.store.SaveNamed(calibrate.Profile{Name: "Test", PCOutputID: dev.ID, TrimsMS: map[string]int{calibrate.DefaultPCID: -30, id: 145}, Channels: map[string]int{id: 2}, DeviceNames: map[string]string{id: "Test"}, VerifiedAt: time.Now()})
	a.cal.syncProfileState(true)
	return a
}
func TestDirectProfileIsolation(t *testing.T) {
	a := logicApp(t)
	a.liveOn.Set(true)
	a.end = func() {}
	a.monitorDelay.Set(65)
	a.matchSavedProfile("test-output")
	if a.h.ActivePeers()[0].CalActive {
		t.Fatal("shared profile leaked")
	}
	a.cal.store.SaveNamed(calibrate.Profile{Name: "Direct", Mode: "direct", PCOutputID: "test-output", TrimsMS: map[string]int{calibrate.DefaultPCID: 0, "0123456789abcdef01234567": 100}, VerifiedAt: time.Now()})
	a.matchSavedProfile("test-output")
	if p := a.h.ActivePeers()[0]; !p.CalActive || p.CalTrimMS != 100 || a.monitorDelay.Peek() != 65 {
		t.Fatalf("direct application: %+v", p)
	}
	a.endLive()
	if a.h.ActivePeers()[0].CalActive {
		t.Fatal("direct correction survived stop")
	}
}

func TestLogicSameProfileRestart(t *testing.T) {
	a := logicApp(t)
	a.monitor = &lan.Receiver{}
	a.monitorOn.Set(true)
	a.end = func() {}
	a.matchSavedProfile("test-output")
	if !a.h.ActivePeers()[0].CalActive {
		t.Fatal("fixture did not auto-apply")
	}
	a.endLive()
	a.monitor = &lan.Receiver{}
	a.monitorOn.Set(true)
	a.cal.lastCheck = time.Time{}
	a.matchSavedProfile("test-output")
	if !a.h.ActivePeers()[0].CalActive {
		t.Error("auto profile not reapplied after restart")
	}
}
func TestLogicFailedProfileSave(t *testing.T) {
	a := logicApp(t)
	a.speakers.storePath = t.TempDir()
	a.applyProfileForOutput("test-output")
	if a.monitorDelay.Peek() != 0 {
		t.Fatal("PC trim changed despite failed write")
	}
	if a.cal.statusKind.Peek() == "success" {
		t.Error("success despite failed device-store write")
	}
}
func TestLogicStaleDriver(t *testing.T) {
	a := logicApp(t)
	old := a.newCalDriver()
	a.cal.driver = old
	a.disconnect()
	a.h = lan.New()
	a.h.BeginCalibration()
	a.h.EnqueueCalibrationPCM("PC", make([]byte, lan.LiveBytes))
	old.End()
	if a.h.CalibrationQueueLen() == 0 {
		t.Error("old driver cleared new host queue")
	}
}
func TestLogicRollbackSaved(t *testing.T) {
	a := logicApp(t)
	a.cal.result = &calibrate.Result{RolledBack: true, PCOutputID: "test", TrimsMS: map[string]int{lan.CalTargetPC: -29}, ProfileTrimsMS: map[string]int{calibrate.DefaultPCID: -29}}
	a.cal.hasResult.Set(true)
	a.cal.profileSaved.Set(false)
	a.saveCalibrationProfile()
	if a.cal.profileSaved.Peek() || a.monitorDelay.Peek() == -29 {
		t.Error("rolled back trim persisted and reactivated")
	}
}
func TestLogicChannelValidation(t *testing.T) {
	p := calibrate.Profile{PCOutputID: "test", SampleRate: 48000, TrimsMS: map[string]int{calibrate.DefaultPCID: 0}, Channels: map[string]int{calibrate.DefaultPCID: 7}}
	path := filepath.Join(t.TempDir(), "profile.json")
	b, _ := json.Marshal(p)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := calibrate.ImportProfile(path); err == nil {
		t.Error("invalid channel 7 accepted")
	}
}

func TestLogicRestoreOverwritten(t *testing.T) {
	a := logicApp(t)
	a.monitor = &lan.Receiver{}
	a.monitorOn.Set(true)
	a.cal.initialTrims = map[string]int{lan.CalTargetPC: 5}
	a.restoreCalibration()
	if a.monitorDelay.Peek() != 5 {
		t.Fatal("setup failed")
	}
	a.cal.lastCheck = time.Time{}
	a.matchSavedProfile("test-output")
	if a.monitorDelay.Peek() != 5 {
		t.Error("automatic profile replaced explicit restore")
	}
}
