package audio

import (
	"github.com/egoist/mygo/audio"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWAV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.wav")
	if e := os.WriteFile(path, Demo(), 0600); e != nil {
		t.Fatal(e)
	}
	song, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer song.Player.Close()
	if song.Player.Duration() != 12*time.Second || song.Peaks[0] == 0 {
		t.Fatal("invalid duration/peaks")
	}
	b, _ := os.ReadFile(path)
	for _, k := range []int{0, 12, 16, 20, 22, 24, 28, 32, 34, 36, 40} {
		b[k] ^= 0xff
		if _, e := parse(b); e == nil {
			t.Errorf("accepted invalid field %d", k)
		}
		b[k] ^= 0xff
	}
	if _, e := parse(b[:len(b)-1]); e == nil {
		t.Fatal("accepted truncated file")
	}
}
func TestWindowsOutput(t *testing.T) {
	if os.Getenv("SORYVU_AUDIO_TEST") != "1" {
		t.Skip("hardware integration")
	}
	path := filepath.Join(t.TempDir(), "test.wav")
	if e := os.WriteFile(path, Demo(), 0600); e != nil {
		t.Fatal(e)
	}
	song, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	p := song.Player
	defer p.Close()
	p.SetVolume(0).Play()
	time.Sleep(650 * time.Millisecond)
	if e := audio.Err(); e != nil {
		t.Fatal(e)
	}
	if p.Position() <= 0 {
		t.Fatal("no progress")
	}
	p.Pause()
	before := p.Position()
	time.Sleep(180 * time.Millisecond) // Allow samples already queued in WASAPI to drain.
	pos := p.Position()
	if pos < before || pos-before > 150*time.Millisecond {
		t.Fatal("unexpected output tail", before, pos)
	}
	time.Sleep(200 * time.Millisecond)
	if p.Position() != pos {
		t.Fatal("pause drift", pos, p.Position())
	}
	p.Play()
	time.Sleep(350 * time.Millisecond)
	if p.Position() <= pos {
		t.Fatal("resume failed")
	}
	p.Stop()
}
func TestMirror(t *testing.T) {
	if os.Getenv("SORYVU_AUDIO_TEST") != "1" {
		t.Skip("hardware")
	}
	outs := Outputs()
	if len(outs) == 0 {
		t.Fatal("no outputs")
	}
	song, e := Calibration()
	if e != nil {
		t.Fatal(e)
	}
	defer song.Player.Close()
	if _, e := song.MirrorTo(Output{ID: -7}, 0, 0); e == nil {
		t.Fatal("invalid speaker")
	}
	m, e := song.MirrorTo(outs[0], 11800*time.Millisecond, 0)
	if e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-m.Result():
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("output stalled")
	}
	m, e = song.MirrorTo(outs[0], 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	time.Sleep(120 * time.Millisecond)
	m.Stop()
}
