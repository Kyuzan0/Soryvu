package calibrate

import (
	"fmt"
	"math"
	"sort"
)

// DefaultPCID identifies the local desktop monitor turn in interleaved schedules.
const DefaultPCID = "PC"

// Stats mirrors cmd/calibrate's summary metrics across repeated pulse pairs.
type Stats struct {
	N      int
	Median float64
	P95    float64
	Worst  float64
	Drift  float64
}

// Summarize computes median, p95 absolute value, worst absolute value, and
// start-to-end drift from ordered measurements in milliseconds.
func Summarize(values []float64) (Stats, error) {
	if len(values) == 0 {
		return Stats{}, ErrTooFewPulses
	}
	sorted := append([]float64(nil), values...)
	absVals := make([]float64, len(values))
	for i, v := range values {
		absVals[i] = math.Abs(v)
	}
	sort.Float64s(sorted)
	sort.Float64s(absVals)
	mid := sorted[len(sorted)/2]
	if len(sorted)%2 == 0 {
		mid = (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
	}
	p95Idx := int(math.Ceil(float64(len(absVals))*0.95)) - 1
	return Stats{
		N:      len(values),
		Median: mid,
		P95:    absVals[p95Idx],
		Worst:  absVals[len(absVals)-1],
		Drift:  values[len(values)-1] - values[0],
	}, nil
}

// Turn describes one scheduled single-speaker chirp window within a continuous
// microphone recording.
type Turn struct {
	Device      string
	ScheduledMS float64
	WindowMS    float64
	referenceMS float64 // actual loopback arrival relative to this turn
}

// BuildSchedule interleaves the reference PC speaker before each remote peer
// turn so clock drift cancels against the nearest PC arrival.
func BuildSchedule(peers []string, rounds, turnMS, guardMS int) ([]Turn, error) {
	if len(peers) == 0 || rounds <= 0 || turnMS <= 0 || guardMS < 0 {
		return nil, ErrInvalidSchedule
	}
	slot := float64(turnMS + guardMS)
	turns := make([]Turn, 0, rounds*len(peers)*2)
	cursor := 0.0
	for r := 0; r < rounds; r++ {
		for _, peer := range peers {
			if peer == "" {
				return nil, ErrInvalidSchedule
			}
			turns = append(turns, Turn{Device: DefaultPCID, ScheduledMS: cursor, WindowMS: float64(turnMS)})
			cursor += slot
			turns = append(turns, Turn{Device: peer, ScheduledMS: cursor, WindowMS: float64(turnMS)})
			cursor += slot
		}
	}
	return turns, nil
}

// DeviceResult holds per-device latency measurements relative to the PC reference.
type DeviceResult struct {
	Device     string
	RelativeMS float64 // positive means this device arrives later than PC
	Stats      Stats
	Rejected   int
}

// AnalyzeRecording measures each scheduled turn in a single continuous mono
// recording and reports each peer's latency relative to its nearest PC turn.
// Using the nearest PC pulse cancels arbitrary recording-start offsets and
// linear microphone clock drift.
func AnalyzeRecording(rec []float64, ref []float64, rate int, turns []Turn, minPulses int) (map[string]DeviceResult, error) {
	if rate <= 0 {
		rate = Rate
	}
	if minPulses <= 0 {
		minPulses = 5
	}
	if len(turns) == 0 || len(rec) < len(ref) {
		return nil, ErrInvalidSchedule
	}

	type obs struct {
		turnIdx int
		device  string
		diffMS  float64 // detected arrival - scheduled start
	}
	var pcObs []obs
	var peerObs []obs
	rejected := make(map[string]int)
	reasons := make(map[string]string)

	for i, turn := range turns {
		start := int(math.Round(turn.ScheduledMS * float64(rate) / 1000))
		end := start + int(math.Round(turn.WindowMS*float64(rate)/1000))
		if start < 0 || end > len(rec) || end-start < len(ref) {
			rejected[turn.Device]++
			reasons[turn.Device] = ErrEmptySignal.Error()
			continue
		}
		det, err := EstimateDelay(rec[start:end], ref, rate)
		if err != nil {
			rejected[turn.Device]++
			reasons[turn.Device] = err.Error()
			continue
		}
		o := obs{turnIdx: i, device: turn.Device, diffMS: det.LagMS - turn.referenceMS}
		if turn.Device == DefaultPCID {
			pcObs = append(pcObs, o)
		} else {
			peerObs = append(peerObs, o)
		}
	}

	if len(pcObs) < minPulses {
		if r := reasons[DefaultPCID]; r != "" {
			return nil, fmt.Errorf("%w: referensi %s hanya memiliki %d/%d pulsa valid (%s)", ErrTooFewPulses, DefaultPCID, len(pcObs), minPulses, r)
		}
		return nil, fmt.Errorf("%w: referensi %s hanya memiliki %d/%d pulsa valid", ErrTooFewPulses, DefaultPCID, len(pcObs), minPulses)
	}

	rel := make(map[string][]float64)
	for _, turn := range turns {
		if turn.Device != DefaultPCID {
			if _, ok := rel[turn.Device]; !ok {
				rel[turn.Device] = nil
			}
		}
	}
	for _, po := range peerObs {
		// Pick the nearest valid PC observation to cancel local mic clock drift.
		nearest := pcObs[0]
		bestDist := absInt(po.turnIdx - nearest.turnIdx)
		for _, cand := range pcObs[1:] {
			if d := absInt(po.turnIdx - cand.turnIdx); d < bestDist {
				nearest = cand
				bestDist = d
			}
		}
		rel[po.device] = append(rel[po.device], po.diffMS-nearest.diffMS)
	}

	out := make(map[string]DeviceResult, len(rel)+1)
	pcVals := make([]float64, len(pcObs))
	for i := range pcObs {
		pcVals[i] = 0
	}
	pcStats, err := Summarize(pcVals)
	if err != nil {
		return nil, err
	}
	out[DefaultPCID] = DeviceResult{
		Device:     DefaultPCID,
		RelativeMS: 0,
		Stats:      pcStats,
		Rejected:   rejected[DefaultPCID],
	}

	for dev, vals := range rel {
		if len(vals) < minPulses {
			if r := reasons[dev]; r != "" {
				return nil, fmt.Errorf("%w: %s hanya memiliki %d/%d pulsa valid (%s)", ErrTooFewPulses, dev, len(vals), minPulses, r)
			}
			return nil, fmt.Errorf("%w: %s hanya memiliki %d/%d pulsa valid", ErrTooFewPulses, dev, len(vals), minPulses)
		}
		st, err := Summarize(vals)
		if err != nil {
			return nil, err
		}
		out[dev] = DeviceResult{
			Device:     dev,
			RelativeMS: st.Median,
			Stats:      st,
			Rejected:   rejected[dev],
		}
	}
	return out, nil
}

// Bounds defines the allowed manual/automatic trim range in milliseconds.
type Bounds struct {
	MinMS int
	MaxMS int
}

// TrimPlan holds the computed per-device trim values and resulting extra lead.
type TrimPlan struct {
	TrimsMS   map[string]int
	TargetMS  float64
	MaxTrimMS int
}

// SolveTrims computes the earliest feasible common presentation time T across
// all devices: T = max(L_i + MinMS_i), ensuring T <= L_i + MaxMS_i for every i.
func SolveTrims(latenciesMS map[string]float64, bounds map[string]Bounds) (TrimPlan, error) {
	if len(latenciesMS) == 0 {
		return TrimPlan{}, ErrNoCommonWindow
	}
	target := math.Inf(-1)
	upper := math.Inf(1)
	for dev, lat := range latenciesMS {
		b, ok := bounds[dev]
		if !ok || b.MaxMS < b.MinMS {
			return TrimPlan{}, fmt.Errorf("%w: batas trim tidak valid untuk %s", ErrNoCommonWindow, dev)
		}
		if low := lat + float64(b.MinMS); low > target {
			target = low
		}
		if high := lat + float64(b.MaxMS); high < upper {
			upper = high
		}
	}
	if target > upper {
		return TrimPlan{}, fmt.Errorf("%w: perlu target %.1f ms tetapi batas maksimum %.1f ms", ErrNoCommonWindow, target, upper)
	}
	trims := make(map[string]int, len(latenciesMS))
	maxTrim := math.MinInt
	for dev, lat := range latenciesMS {
		b := bounds[dev]
		t := int(math.Round(target - lat))
		if t < b.MinMS {
			t = b.MinMS
		} else if t > b.MaxMS {
			t = b.MaxMS
		}
		trims[dev] = t
		if t > maxTrim {
			maxTrim = t
		}
	}
	return TrimPlan{
		TrimsMS:   trims,
		TargetMS:  target,
		MaxTrimMS: maxTrim,
	}, nil
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
