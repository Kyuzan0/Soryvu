package calibrate

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
)

type fakeDriver struct {
	mu       sync.Mutex
	begun    bool
	ended    bool
	trims    map[string]int
	reverted map[string]int
	enqueued int
}

func (f *fakeDriver) Begin()                    { f.mu.Lock(); f.begun = true; f.mu.Unlock() }
func (f *fakeDriver) End()                      { f.mu.Lock(); f.ended = true; f.mu.Unlock() }
func (f *fakeDriver) EnqueuePCM(string, []byte) { f.mu.Lock(); f.enqueued++; f.mu.Unlock() }
func (f *fakeDriver) SetTrim(k, _ string, ms int, _ time.Duration) {
	f.mu.Lock()
	f.trims[k] = ms
	f.mu.Unlock()
}
func (f *fakeDriver) RevertTrim(k string, ms int) {
	f.mu.Lock()
	f.reverted[k] = ms
	f.mu.Unlock()
}

func makeFakeRecording(ref []float64, turns []Turn, leadMS int, absLat map[string]float64) []float32 {
	totalMS := leadMS + int(turns[len(turns)-1].ScheduledMS) + int(turns[len(turns)-1].WindowMS) + 300
	out := make([]float32, totalMS*Rate/1000)
	for _, turn := range turns {
		pos := int(math.Round((float64(leadMS) + turn.ScheduledMS + absLat[turn.Device]) * Rate / 1000))
		for i, s := range ref {
			if j := pos + i; j >= 0 && j < len(out) {
				out[j] += float32(s * 0.6)
			}
		}
	}
	return out
}

func TestRunEndToEndWithSliceBackend(t *testing.T) {
	ref := GenerateChirp(DefaultChirpConfig())
	baseTurns, _ := BuildSchedule([]string{"peer1"}, 5, 450, 200)
	baseAudio := makeFakeRecording(ref, baseTurns, 500, map[string]float64{"PC": 240, "peer1": 12})

	driver := &fakeDriver{trims: map[string]int{}, reverted: map[string]int{}}
	// Use a manual-only peer to verify legacy fallback skips verification pass cleanly.
	res, err := Run(context.Background(), driver, Config{
		MicBackend: audiocapture.NewSliceBackend(audiocapture.Format{SampleRate: Rate, Channels: 1}, baseAudio),
		PCOutputID: "win-1",
		Targets: []Target{
			{Key: "PC", ProfileID: "PC", Name: "XFW-M18", Bounds: Bounds{MinMS: -80, MaxMS: 350}, CanAutoApply: true, InitialTrim: 0},
			{Key: "peer1", ProfileID: "id-1", Name: "Legacy Phone", Bounds: Bounds{MinMS: -10, MaxMS: 350}, CanAutoApply: false, InitialTrim: 0},
		},
		Rounds:   5,
		TurnMS:   450,
		GuardMS:  200,
		WarmupMS: 500,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !driver.begun || !driver.ended {
		t.Fatal("driver Begin/End not balanced")
	}
	if res.TrimsMS["PC"] != -80 || res.TrimsMS["peer1"] != 148 {
		t.Fatalf("unexpected solved trims: %+v", res.TrimsMS)
	}
	if res.PCOutputID != "win-1" {
		t.Fatalf("expected captured PCOutputID=win-1, got %q", res.PCOutputID)
	}
	if _, ok := res.ProfileBaselineMS["id-1"]; !ok {
		t.Fatalf("expected ProfileBaselineMS keyed by stable ProfileID id-1, got %+v", res.ProfileBaselineMS)
	}
	if !res.LipSyncWarning || res.EffectiveLatencyMS != SharedLeadMS+148 {
		t.Fatalf("expected lip-sync warning at 308 ms, got eff=%d warn=%v", res.EffectiveLatencyMS, res.LipSyncWarning)
	}
	if len(res.ManualOnly) != 1 || res.ManualOnly[0] != "Legacy Phone" {
		t.Fatalf("unexpected ManualOnly: %+v", res.ManualOnly)
	}
	if !res.NeedsRouteConfirm {
		t.Fatal("expected NeedsRouteConfirm when Android RouteID is empty")
	}
	if len(driver.reverted) != 0 {
		t.Fatalf("unexpected rollback on success: %+v", driver.reverted)
	}
}

func TestClosedLoopRefinementMath(t *testing.T) {
	// Reproduce screenshot run: trims {-50, +96, +90} produced residuals {0, -18.0, -18.3}.
	prev := map[string]int{"PC": -50, "HP1": 96, "HP2": 90}
	res := map[string]float64{"PC": 0, "HP1": -18.0, "HP2": -18.3}
	refined := make(map[string]float64, len(prev))
	for k, r := range res {
		refined[k] = r - float64(prev[k])
	}
	plan, err := SolveTrims(refined, map[string]Bounds{
		"PC":  {MinMS: -50, MaxMS: 350},
		"HP1": {MinMS: -10, MaxMS: 350},
		"HP2": {MinMS: -10, MaxMS: 350},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.TrimsMS["PC"] != -50 || plan.TrimsMS["HP1"] != 114 || plan.TrimsMS["HP2"] != 108 {
		t.Fatalf("unexpected refined trims: %+v, want PC=-50 HP1=114 HP2=108", plan.TrimsMS)
	}
}
