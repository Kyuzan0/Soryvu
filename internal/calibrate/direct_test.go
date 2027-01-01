package calibrate

import (
	"errors"
	"math"
	"testing"
)

type fakeOutput struct{ windows [][]float64 }

func (f *fakeOutput) ReferenceWindows(w [][]float64) { f.windows = w }
func (f *fakeOutput) PlayReference([]float32) func() { return func() {} }

func TestDirectReferenceAndFixedPC(t *testing.T) {
	turns, err := BuildSchedule([]string{"hp"}, 5, 750, 0)
	if err != nil {
		t.Fatal(err)
	}
	ref := GenerateChirp(DefaultChirpConfig())
	f := new(fakeOutput)
	p := prepareDirect(f, turns, 0, len(turns)*750, StereoPCM16(ref), nil)
	for _, turn := range turns {
		start := int(turn.ScheduledMS) * Rate / 1000
		var energy float64
		for _, s := range p.samples[start : start+len(ref)] {
			energy += math.Abs(float64(s))
		}
		if (energy > 0) != (turn.Device == DefaultPCID) {
			t.Fatal("incorrect PC playback mask")
		}
	}
	for _, w := range f.windows {
		copy(w[40*Rate/1000:], ref)
	}
	if err := p.measure(turns); err != nil || f.windows != nil {
		t.Fatalf("reference collection: %v", err)
	}
	raw := makeFakeRecording(ref, turns, 0, map[string]float64{DefaultPCID: 240, "hp": 100})
	rec := make([]float64, len(raw))
	for i, v := range raw {
		rec[i] = float64(v)
	}
	r, err := AnalyzeRecording(rec, ref, Rate, turns, 5)
	if err != nil || math.Abs(r["hp"].RelativeMS+100) > 1 {
		t.Fatalf("offset: %v %v", r, err)
	}
	bounds := map[string]Bounds{DefaultPCID: {}, "hp": {MinMS: -10, MaxMS: 350}}
	plan, err := SolveTrims(map[string]float64{DefaultPCID: 0, "hp": r["hp"].RelativeMS}, bounds)
	if err != nil || plan.TrimsMS[DefaultPCID] != 0 || plan.TrimsMS["hp"] != 100 {
		t.Fatalf("plan %v %v", plan, err)
	}
	if _, err := SolveTrims(map[string]float64{DefaultPCID: 0, "hp": 30}, bounds); !errors.Is(err, ErrNoCommonWindow) {
		t.Fatal(err)
	}
	if err := prepareDirect(f, turns, 0, len(turns)*750, StereoPCM16(ref), nil).measure(turns); err == nil {
		t.Fatal("accepted missing Windows reference")
	}
}
