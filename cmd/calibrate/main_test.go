package main

import (
	"math"
	"path/filepath"
	"soryvu/internal/audio"
	"testing"
)

func TestMeasure(t *testing.T) {
	p := filepath.Join(t.TempDir(), "calibration.wav")
	if e := generate(p); e != nil {
		t.Fatal(e)
	}
	if generate(p) == nil {
		t.Fatal("overwrote WAV")
	}
	tr, e := audio.Load(p)
	if e != nil {
		t.Fatal(e)
	}
	const delay = 48 * 17 * 4
	for i := len(tr.PCM) - 2; i >= delay; i -= 4 {
		copy(tr.PCM[i:i+2], tr.PCM[i-delay:i-delay+2])
	}
	for i := 2; i < delay; i += 4 {
		tr.PCM[i] = 0
		tr.PCM[i+1] = 0
	}
	s, e := compare(tr)
	if e != nil || s.N != 600 || math.Abs(s.P95-17) > .02 || math.Abs(s.Drift) > .02 {
		t.Fatal(s, e)
	}
	clear(tr.PCM[:48000*4])
	if s, e = compare(tr); e == nil && s.N == 600 {
		t.Fatal("silent gap ignored")
	}
}
