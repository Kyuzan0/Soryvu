package lan

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"
	"time"
)

func auditLocalHost() *Host {
	h := New()
	h.beginLive(true)
	h.peers["fixture"] = &Peer{Code: "speaker", allowed: true, seen: time.Now(), IP: "192.0.2.1", CanCalibrate: true}
	return h
}
func TestLogicChannelOnly(t *testing.T) {
	h := auditLocalHost()
	h.SetPeerChannel("speaker", ChannelRight)
	r := &Receiver{}
	r.Delay(42)
	r.applyCalCommand(h.peers["fixture"].cal)
	if h.ActivePeers()[0].CalActive || r.EffectiveDelay() != 42 {
		t.Error("host reports automatic 0 ms, receiver retains manual 42 ms")
	}
}
func TestLogicTargetedFrame(t *testing.T) {
	h := auditLocalHost()
	h.pushWithTarget(bytes.Repeat([]byte{1}, LiveBytes), time.Now(), CalTargetPC)
	w := call(h, "/frame", "fixture")
	var p Packet
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p.PCM) != LiveBytes {
		t.Fatal("invalid fixture")
	}
	if !bytes.Equal(p.PCM, make([]byte, LiveBytes)) {
		t.Error("PC-only pulse reaches other receiver via frame")
	}
}
func TestLogicSessionReset(t *testing.T) {
	h := auditLocalHost()
	h.BeginCalibration()
	h.EnqueueCalibrationPCM(CalTargetPC, make([]byte, LiveBytes))
	h.Idle()
	h.Live()
	b := bytes.Repeat([]byte{1}, LiveBytes)
	if _, active := h.nextCapturePCM(b); active {
		t.Error("new live session still masked by previous calibration")
	}
}
func TestLogicMetadataLock(t *testing.T) {
	h := auditLocalHost()
	rd, wr := io.Pipe()
	defer wr.Close()
	req := httptest.NewRequest("POST", "/calibrate/hello", rd)
	req.Header.Set("X-Soryvu", "1")
	req.Header.Set("X-Session", "fixture")
	done := make(chan struct{})
	go func() { defer close(done); h.ServeHTTP(httptest.NewRecorder(), req) }()
	if _, err := wr.Write([]byte("{")); err != nil {
		t.Fatal(err)
	}
	checked := make(chan struct{})
	go func() { h.ActivePeers(); close(checked) }()
	select {
	case <-checked:
	case <-time.After(150 * time.Millisecond):
		t.Error("peer snapshot waits for metadata I/O")
	}
	wr.Close()
	<-done
	<-checked
}
func TestLogicReconnectChannel(t *testing.T) {
	h := New()
	_, j := joinWithHeaders(h, nil)
	h.Decide(j.Code, true)
	_, grant := fetchToken(h, j.Key)
	h.SetPeerChannel(j.Code, ChannelRight)
	call(h, "/leave", j.Key)
	_, j2 := joinWithHeaders(h, map[string]string{"X-Reconnect-Token": grant.Token})
	if !j2.Approved || h.ActivePeers()[0].Channel != ChannelRight {
		t.Fatal("setup failed")
	}
	var pkt Packet
	w := call(h, "/frame?push=1", j2.Key)
	if json.Unmarshal(w.Body.Bytes(), &pkt) != nil {
		t.Fatal("bad frame")
	}
	r := &Receiver{}
	r.applyCalCommand(pkt.Cal)
	if ok, ch := r.HostChannel(); !ok || ch != ChannelRight {
		t.Error("host restored Right, receiver does not see host channel")
	}
}

func TestMetadataForDepartedSpeakerIsDiscarded(t *testing.T) {
	h := auditLocalHost()
	peer := h.peers["fixture"]
	delete(h.peers, "fixture")
	req := httptest.NewRequest("POST", "/calibrate/hello", bytes.NewBufferString(`{"name":"late"}`))
	w := httptest.NewRecorder()
	h.handleCalHello(w, req, "fixture", peer)
	if w.Code != 403 || peer.Name != "" {
		t.Fatal("late hello modified a departed peer")
	}
}

func TestTargetSpeakerStillReceivesPulse(t *testing.T) {
	h := auditLocalHost()
	pcm := bytes.Repeat([]byte{1}, LiveBytes)
	h.pushWithTarget(pcm, time.Now(), "speaker")
	var p Packet
	if err := json.Unmarshal(call(h, "/frame", "fixture").Body.Bytes(), &p); err != nil || !bytes.Equal(p.PCM, pcm) {
		t.Fatal("target pulse lost")
	}
}
