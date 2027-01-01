package calibrate

import (
	"errors"
	"math"
	"math/rand"
	"testing"
)

func place(dst, src []float64, offset int, gain float64) {
	for i, s := range src {
		if j := offset + i; j >= 0 && j < len(dst) {
			dst[j] += s * gain
		}
	}
}

func TestEstimateDelayKnownOffsetsAndGains(t *testing.T) {
	ref := GenerateChirp(DefaultChirpConfig())
	for _, tc := range []struct {
		delayMS float64
		gain    float64
	}{
		{0, 1.0},
		{17, 0.5},
		{148, 0.2},
		{228, 0.05},
		{12.37, 0.8},
	} {
		rec := make([]float64, Rate) // 1 s window
		place(rec, ref, int(math.Round(tc.delayMS*Rate/1000)), tc.gain)
		det, err := EstimateDelay(rec, ref, Rate)
		if err != nil {
			t.Fatalf("%+v: unexpected error: %v", tc, err)
		}
		if math.Abs(det.LagMS-tc.delayMS) > 0.2 {
			t.Fatalf("%+v: got %.3f ms, want %.3f ms", tc, det.LagMS, tc.delayMS)
		}
	}
}

func TestEstimateDelayWithNoiseAndEcho(t *testing.T) {
	ref := GenerateChirp(DefaultChirpConfig())
	rng := rand.New(rand.NewSource(42))
	rec := make([]float64, Rate)
	// Direct path at 95 ms, two room echoes attenuated by -9 dB and -12 dB.
	place(rec, ref, 95*48, 0.7)
	place(rec, ref, 110*48, 0.25)
	place(rec, ref, 130*48, 0.17)
	// Add background noise.
	for i := range rec {
		rec[i] += rng.NormFloat64() * 0.02
	}
	det, err := EstimateDelay(rec, ref, Rate)
	if err != nil {
		t.Fatalf("expected detection under noise+echo, got %v", err)
	}
	if math.Abs(det.LagMS-95.0) > 1.0 {
		t.Fatalf("got %.3f ms, want ~95 ms", det.LagMS)
	}
}

func TestEstimateDelayRejectsBadSignals(t *testing.T) {
	ref := GenerateChirp(DefaultChirpConfig())

	// Too short.
	if _, err := EstimateDelay(make([]float64, 100), ref, Rate); !errors.Is(err, ErrEmptySignal) {
		t.Fatalf("short: got %v, want ErrEmptySignal", err)
	}

	// Silence.
	if _, err := EstimateDelay(make([]float64, Rate/2), ref, Rate); !errors.Is(err, ErrSilent) {
		t.Fatalf("silent: got %v, want ErrSilent", err)
	}

	// Pure noise (missing pulse).
	rng := rand.New(rand.NewSource(7))
	noise := make([]float64, Rate)
	for i := range noise {
		noise[i] = rng.NormFloat64() * 0.05
	}
	if _, err := EstimateDelay(noise, ref, Rate); !errors.Is(err, ErrLowConfidence) {
		t.Fatalf("noise: got %v, want ErrLowConfidence", err)
	}

	// Clipped recording (>1% at ceiling).
	clipped := make([]float64, Rate)
	for i := 0; i < Rate/10; i++ {
		clipped[i] = 1.0
	}
	if _, err := EstimateDelay(clipped, ref, Rate); !errors.Is(err, ErrClipped) {
		t.Fatalf("clipped: got %v, want ErrClipped", err)
	}

	// Ambiguous twin pulses of equal strength.
	twin := make([]float64, Rate)
	place(twin, ref, 100*48, 0.5)
	place(twin, ref, 250*48, 0.5)
	if _, err := EstimateDelay(twin, ref, Rate); !errors.Is(err, ErrAmbiguousPulse) {
		t.Fatalf("twin: got %v, want ErrAmbiguousPulse", err)
	}
}

func TestAnalyzeRecordingInterleavedWithDrift(t *testing.T) {
	ref := GenerateChirp(DefaultChirpConfig())
	turns, err := BuildSchedule([]string{"I2216", "Redmi"}, 6, 400, 150)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate realistic XFW-M18 + two phones:
	// absolute latencies: PC=260ms, I2216=32ms (-228ms vs PC), Redmi=49ms (-211ms vs PC)
	// plus an arbitrary +35 ms recording-start offset and subtle linear drift.
	absLat := map[string]float64{
		"PC":    260,
		"I2216": 32,
		"Redmi": 49,
	}
	totalMS := turns[len(turns)-1].ScheduledMS + turns[len(turns)-1].WindowMS + 200
	rec := make([]float64, int(totalMS*Rate/1000))
	for i, turn := range turns {
		driftMS := float64(i) * 0.25 // simulated mic clock drift
		posMS := turn.ScheduledMS + absLat[turn.Device] + 35 + driftMS
		place(rec, ref, int(math.Round(posMS*Rate/1000)), 0.6)
	}

	res, err := AnalyzeRecording(rec, ref, Rate, turns, 5)
	if err != nil {
		t.Fatalf("AnalyzeRecording failed: %v", err)
	}
	if math.Abs(res["I2216"].RelativeMS-(-228)) > 1.0 {
		t.Fatalf("I2216 relative = %.2f ms, want -228 ms", res["I2216"].RelativeMS)
	}
	if math.Abs(res["Redmi"].RelativeMS-(-211)) > 1.0 {
		t.Fatalf("Redmi relative = %.2f ms, want -211 ms", res["Redmi"].RelativeMS)
	}
	if res["I2216"].Stats.N != 6 || res["Redmi"].Stats.N != 6 {
		t.Fatalf("unexpected pulse counts: I2216=%d Redmi=%d", res["I2216"].Stats.N, res["Redmi"].Stats.N)
	}

	// Missing peer must return ErrTooFewPulses instead of being silently omitted.
	recMissing := make([]float64, int(totalMS*Rate/1000))
	for _, turn := range turns {
		if turn.Device == "Redmi" {
			continue
		}
		posMS := turn.ScheduledMS + absLat[turn.Device]
		place(recMissing, ref, int(math.Round(posMS*Rate/1000)), 0.6)
	}
	if _, err := AnalyzeRecording(recMissing, ref, Rate, turns, 5); !errors.Is(err, ErrTooFewPulses) {
		t.Fatalf("missing peer: got %v, want ErrTooFewPulses", err)
	}
}

func TestSolveTrimsRealWorldAndInfeasible(t *testing.T) {
	bounds := map[string]Bounds{
		"PC":    {MinMS: -80, MaxMS: 350},
		"I2216": {MinMS: -10, MaxMS: 350},
		"Redmi": {MinMS: -10, MaxMS: 350},
	}
	// PC is 228 ms later than I2216, Redmi is 17 ms later than I2216.
	plan, err := SolveTrims(map[string]float64{
		"PC":    228,
		"I2216": 0,
		"Redmi": 17,
	}, bounds)
	if err != nil {
		t.Fatalf("SolveTrims failed: %v", err)
	}
	if plan.TrimsMS["PC"] != -80 || plan.TrimsMS["I2216"] != 148 || plan.TrimsMS["Redmi"] != 131 {
		t.Fatalf("unexpected trims: %+v", plan)
	}
	if plan.TargetMS != 148 || plan.MaxTrimMS != 148 {
		t.Fatalf("unexpected target/maxTrim: %+v", plan)
	}

	// Infeasible case: PC late by 500 ms exceeds phone MaxMS=350 + PC MinMS=-80 (430 ms).
	if _, err := SolveTrims(map[string]float64{
		"PC":    500,
		"I2216": 0,
	}, bounds); !errors.Is(err, ErrNoCommonWindow) {
		t.Fatalf("expected ErrNoCommonWindow, got %v", err)
	}
}

func TestPilotAndStereoPCM16(t *testing.T) {
	pilot := GeneratePilot(Rate, 250, 100, 0.03)
	if len(pilot) != Rate/10 {
		t.Fatalf("pilot len = %d, want %d", len(pilot), Rate/10)
	}
	pcm := StereoPCM16([]float64{0, 0.5, -0.5, 1.5, -1.5})
	if len(pcm) != 20 {
		t.Fatalf("pcm len = %d, want 20", len(pcm))
	}
}
