package lan

import (
	"bytes"
	"os"
	"soryvu/internal/audio"
	"strings"
	"testing"
	"time"
)

func TestLoopback(t *testing.T) {
	if os.Getenv("SORYVU_LOOPBACK_TEST") != "1" {
		t.Skip("integration")
	}
	// No listener, no file, no remote peers. Only check packet sizes.
	h := New()
	stop, done, e := h.Capture()
	if e != nil {
		t.Fatal(e)
	}
	defer stop()
	song, e := audio.Calibration()
	if e != nil {
		t.Fatal(e)
	}
	defer song.Player.Close()
	song.Player.SetVolume(0).Play()
	select {
	case e := <-done:
		t.Fatal(e)
	case <-time.After(time.Second):
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seq < 1 {
		t.Fatal("no packets")
	}
	t.Log("captured blocks", h.seq)
}

func TestCableMonitor(t *testing.T) {
	if os.Getenv("SORYVU_CABLE_TEST") != "1" {
		t.Skip("requires separate VB-CABLE endpoint")
	}
	h := New()
	local := &Receiver{} // muted physical monitor
	stop, done, e := h.StartCapture(local)
	if e != nil {
		t.Fatal(e)
	}
	defer stop()
	song, e := audio.Calibration()
	if e != nil {
		t.Fatal(e)
	}
	defer song.Player.Close()
	var mirror *audio.Mirror
	for _, d := range audio.Outputs() {
		if strings.HasPrefix(d.Name, "CABLE Input (VB-Audio") {
			mirror, e = song.MirrorTo(d, 0, 20)
			if e != nil {
				t.Fatal(e)
			}
			break
		}
	}
	if mirror == nil {
		t.Fatal("VB-CABLE not available to WinMM")
	}
	defer mirror.Stop()
	deadline := time.Now().Add(2500 * time.Millisecond)
	nonzero := false
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatal(err)
		case <-time.After(35 * time.Millisecond):
		}
		h.mu.Lock()
		for _, p := range h.ring {
			if !bytes.Equal(p.PCM, make([]byte, LiveBytes)) {
				nonzero = true
			}
		}
		h.mu.Unlock()
		if nonzero && h.HasSignal() && local.rendered.Load() > 48000 {
			return
		}
	}
	t.Fatalf("detected signal %t, monitor frames %d", nonzero, local.rendered.Load())
}
