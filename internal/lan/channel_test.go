package lan

import (
	"encoding/binary"
	"testing"
)

func makeStereoFrame(l, r int16) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint16(b[0:], uint16(l))
	binary.LittleEndian.PutUint16(b[2:], uint16(r))
	return b
}

func readStereoFrame(b []byte) (l, r int16) {
	return int16(binary.LittleEndian.Uint16(b[0:])), int16(binary.LittleEndian.Uint16(b[2:]))
}

func TestApplyChannelPCM(t *testing.T) {
	src := makeStereoFrame(1000, -400)
	dst := make([]byte, 4)

	applyChannelPCM(dst, src, ChannelStereo)
	if l, r := readStereoFrame(dst); l != 1000 || r != -400 {
		t.Fatalf("stereo = (%d, %d), want (1000, -400)", l, r)
	}
	applyChannelPCM(dst, src, ChannelLeft)
	if l, r := readStereoFrame(dst); l != 1000 || r != 1000 {
		t.Fatalf("left = (%d, %d), want (1000, 1000)", l, r)
	}
	applyChannelPCM(dst, src, ChannelRight)
	if l, r := readStereoFrame(dst); l != -400 || r != -400 {
		t.Fatalf("right = (%d, %d), want (-400, -400)", l, r)
	}
	applyChannelPCM(dst, src, ChannelMono)
	if l, r := readStereoFrame(dst); l != 300 || r != 300 {
		t.Fatalf("mono = (%d, %d), want (300, 300)", l, r)
	}
	// Overflow safety at int16 limits.
	applyChannelPCM(dst, makeStereoFrame(32000, 32000), ChannelMono)
	if l, r := readStereoFrame(dst); l != 32000 || r != 32000 {
		t.Fatalf("mono overflow = (%d, %d), want (32000, 32000)", l, r)
	}
}

func TestHostChannelSwapAndReceiverNoDoubleFilter(t *testing.T) {
	h := New()
	h.peers["k1"] = &Peer{Code: "p1", allowed: true, Channel: ChannelLeft}
	h.peers["k2"] = &Peer{Code: "p2", allowed: true, Channel: ChannelRight}
	h.SetLocalChannel(ChannelStereo)

	if n := h.SwapChannels(); n != 2 {
		t.Fatalf("SwapChannels changed = %d, want 2", n)
	}
	if h.peers["k1"].Channel != ChannelRight || h.peers["k2"].Channel != ChannelLeft {
		t.Fatalf("unexpected channels after swap: p1=%d p2=%d", h.peers["k1"].Channel, h.peers["k2"].Channel)
	}

	// Channel-only CalCommand must NOT override manual delay on receiver.
	r := &Receiver{}
	r.Delay(42)
	r.applyCalCommand(h.peers["k1"].cal)
	if active, ch := r.HostChannel(); !active || ch != ChannelRight {
		t.Fatalf("HostChannel = (%v, %d), want (true, %d)", active, ch, ChannelRight)
	}
	if got := r.EffectiveDelay(); got != 42 {
		t.Fatalf("channel-only update clobbered manual delay: got %d, want 42", got)
	}
}

func TestPingSpeakerDoesNotEnterCalibrationMode(t *testing.T) {
	h := New()
	h.beginLive(true)
	h.PingSpeaker("p1")
	if h.cal != nil && h.cal.active {
		t.Fatal("PingSpeaker must not turn on persistent calibration mode")
	}
	buf := make([]byte, LiveBytes)
	target, active := h.nextCapturePCM(buf)
	if !active || target != "p1" {
		t.Fatalf("first ping block = (%q, %v), want (p1, true)", target, active)
	}
	// Drain remaining ping blocks and verify live audio resumes cleanly.
	for i := 0; i < 30; i++ {
		_, active = h.nextCapturePCM(buf)
		if !active {
			return
		}
	}
	t.Fatal("ping queue did not return to normal live mode")
}
