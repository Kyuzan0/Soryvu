package lan

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDirectReferenceBeforeMask(t *testing.T) {
	h := New()
	h.beginLive(false)
	h.BeginCalibration()
	defer h.EndCalibration()
	w := [][]float64{make([]float64, 1)}
	h.ReferenceWindows(w)
	h.EnqueueCalibrationPCM(CalTargetPC, make([]byte, LiveBytes))
	buf := make([]byte, LiveBytes)
	buf[1], buf[3] = 64, 64
	target, active := h.nextCapturePCM(buf)
	h.ReferenceWindows(nil)
	if !active || target != CalTargetPC || w[0][0] != .5 || buf[1] != 0 {
		t.Fatal("wrong loopback reference or stream substitution")
	}
}

func TestCalibrationMaskingAndCaptureHook(t *testing.T) {
	h := New()
	h.beginLive(true)
	h.BeginCalibration()

	tone := make([]byte, LiveBytes)
	for i := 0; i < len(tone); i += 2 {
		tone[i] = 0x40
	}
	h.EnqueueCalibrationPCM("peerA", tone)
	if got := h.CalibrationQueueLen(); got != 1 {
		t.Fatalf("queue len = %d, want 1", got)
	}

	buf := make([]byte, LiveBytes)
	target, active := h.nextCapturePCM(buf)
	if !active || target != "peerA" {
		t.Fatalf("nextCapturePCM = (%q, %v), want (peerA, true)", target, active)
	}
	if buf[0] != 0x40 {
		t.Fatal("expected injected tone in buffer")
	}

	pkt := h.pushWithTarget(buf, time.Now(), target)
	if pkt.Target != "peerA" {
		t.Fatalf("packet target = %q, want peerA", pkt.Target)
	}
	if maskedPC := maskPacketFor(pkt, CalTargetPC); maskedPC.PCM[0] != 0 {
		t.Fatal("PC monitor must receive silence during peerA turn")
	}
	if maskedPeer := maskPacketFor(pkt, "peerA"); maskedPeer.PCM[0] != 0x40 {
		t.Fatal("peerA must receive active chirp during its turn")
	}
	if maskedOther := maskPacketFor(pkt, "peerB"); maskedOther.PCM[0] != 0 {
		t.Fatal("peerB must receive silence during peerA turn")
	}

	// Between turns, calibration returns silence without exiting live mode.
	target, active = h.nextCapturePCM(buf)
	if !active || target != CalTargetAll || buf[0] != 0 {
		t.Fatalf("idle calibration block = (%q, %v, %d), want (ALL, true, 0)", target, active, buf[0])
	}
	h.EndCalibration()
	buf[0] = 99
	target, active = h.nextCapturePCM(buf)
	if active || target != "" || buf[0] != 99 {
		t.Fatalf("after EndCalibration = (%q, %v, %d), want untouched buffer", target, active, buf[0])
	}
}

func TestCalHelloAndFrameCalibrationCommand(t *testing.T) {
	h := New()
	// Join a peer.
	joinReq := httptest.NewRequest("POST", "https://127.0.0.1:4318/join", nil)
	joinReq.Header.Set("X-Soryvu", "1")
	joinReq.RemoteAddr = "192.168.1.20:50000"
	joinW := httptest.NewRecorder()
	h.ServeHTTP(joinW, joinReq)
	var j struct{ Key, Code string }
	if err := json.Unmarshal(joinW.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}

	// Send /calibrate/hello before approval.
	body, _ := json.Marshal(CalHello{ID: "dev-123", Name: "I2216", SupportsTrim: true})
	helloReq := httptest.NewRequest("POST", "https://127.0.0.1:4318/calibrate/hello", bytes.NewReader(body))
	helloReq.Header.Set("X-Soryvu", "1")
	helloReq.Header.Set("X-Session", j.Key)
	helloReq.RemoteAddr = "192.168.1.20:50000"
	helloW := httptest.NewRecorder()
	h.ServeHTTP(helloW, helloReq)
	if helloW.Code != http.StatusOK {
		t.Fatalf("hello code = %d, want 200", helloW.Code)
	}

	h.Decide(j.Code, true)
	peers := h.ActivePeers()
	if len(peers) != 1 || peers[0].InstallID != "dev-123" || peers[0].Name != "I2216" || !peers[0].CanCalibrate {
		t.Fatalf("unexpected active peers: %+v", peers)
	}

	// Set calibration trim and verify it rides on /frame.
	if !h.SetPeerCalibration(j.Code, "sess-1", 148, 5*time.Second) {
		t.Fatal("SetPeerCalibration failed")
	}
	frameReq := httptest.NewRequest("POST", "https://127.0.0.1:4318/frame?push=1", nil)
	frameReq.Header.Set("X-Soryvu", "1")
	frameReq.Header.Set("X-Session", j.Key)
	frameReq.RemoteAddr = "192.168.1.20:50000"
	frameW := httptest.NewRecorder()
	h.ServeHTTP(frameW, frameReq)
	var pkt Packet
	if err := json.Unmarshal(frameW.Body.Bytes(), &pkt); err != nil {
		t.Fatal(err)
	}
	if pkt.Cal == nil || pkt.Cal.TrimMS != 148 || pkt.Cal.Session != "sess-1" {
		t.Fatalf("unexpected frame cal command: %+v", pkt.Cal)
	}
}

func TestReceiverEffectiveDelayAndExpiry(t *testing.T) {
	r := &Receiver{}
	r.Delay(20)
	if got := r.EffectiveDelay(); got != 20 {
		t.Fatalf("manual delay = %d, want 20", got)
	}

	// Auto trim overrides manual delay without double counting.
	r.applyCalCommand(&CalCommand{Session: "s1", TrimMS: 148, ExpiresMS: time.Now().Add(200 * time.Millisecond).UnixMilli()})
	if active, ms := r.AutoTrim(); !active || ms != 148 {
		t.Fatalf("AutoTrim = (%v, %d), want (true, 148)", active, ms)
	}
	if got := r.EffectiveDelay(); got != 148 {
		t.Fatalf("effective delay = %d, want 148", got)
	}

	// Expired temporary calibration automatically reverts to manual delay.
	r.applyCalCommand(&CalCommand{Session: "s1", TrimMS: 148, ExpiresMS: time.Now().Add(-10 * time.Millisecond).UnixMilli()})
	if active, _ := r.AutoTrim(); active {
		t.Fatal("expected expired calibration to clear")
	}
	if got := r.EffectiveDelay(); got != 20 {
		t.Fatalf("reverted delay = %d, want 20", got)
	}

	// Explicit Clear also reverts cleanly.
	r.applyCalCommand(&CalCommand{Session: "s2", TrimMS: 90})
	r.applyCalCommand(&CalCommand{Clear: true})
	if got := r.EffectiveDelay(); got != 20 {
		t.Fatalf("cleared delay = %d, want 20", got)
	}
}

func TestActivePeersDeterministicOrder(t *testing.T) {
	h := New()
	now := time.Now()
	h.peers["k3"] = &Peer{Code: "c3", IP: "192.168.2.102", Name: "Redmi Note 5", allowed: true, seen: now}
	h.peers["k1"] = &Peer{Code: "c1", IP: "192.168.2.115", Name: "I2216", allowed: true, seen: now}
	h.peers["k2"] = &Peer{Code: "c2", IP: "192.168.2.110", Name: "I2216", allowed: true, seen: now}
	h.peers["k4"] = &Peer{Code: "c4", IP: "192.168.2.110", Name: "i2216", allowed: true, seen: now}

	for i := 0; i < 20; i++ {
		peers := h.ActivePeers()
		if len(peers) != 4 {
			t.Fatalf("len = %d, want 3", len(peers))
		}
		if peers[0].Code != "c2" || peers[1].Code != "c4" || peers[2].Code != "c1" || peers[3].Code != "c3" {
			t.Fatalf("iter %d: unexpected peer order", i)
		}
	}
}
