package calibrate

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/audiocapture"
)

const (
	// SharedLeadMS mirrors lan.SharedLead (160 ms) for effective latency estimates.
	SharedLeadMS = 160
	DirectLeadMS = 55
	// LipSyncWarnMS triggers a video/game lip-sync warning when total latency exceeds this threshold.
	LipSyncWarnMS = 180
)

// MicDevice represents a selectable physical audio device.
type MicDevice struct {
	ID        string
	Name      string
	IsDefault bool
}

// ListPhysicalMicrophones returns available microphone devices excluding
// VB-Audio Virtual Cable / CABLE Output endpoints.
func ListPhysicalMicrophones() ([]MicDevice, error) {
	devices, err := audiocapture.Devices()
	if err != nil {
		return nil, err
	}
	var out []MicDevice
	for _, d := range devices {
		if d.Kind != audiocapture.KindMicrophone {
			continue
		}
		low := strings.ToLower(d.Name)
		if strings.Contains(low, "vb-audio") || strings.Contains(low, "cable output") {
			continue
		}
		out = append(out, MicDevice{ID: d.ID, Name: d.Name, IsDefault: d.IsDefault})
	}
	return out, nil
}

// SystemOutputDevice returns the active physical Windows render device ID and name.
func SystemOutputDevice() (MicDevice, error) {
	d, err := audiocapture.SystemDevice()
	if err != nil {
		return MicDevice{}, err
	}
	return MicDevice{ID: d.ID, Name: d.Name, IsDefault: d.IsDefault}, nil
}

// Target describes one speaker participant in a calibration session.
type Target struct {
	Key          string // "PC" or peer Code used for stream masking
	ProfileID    string // "PC" or peer stable install ID
	Name         string
	RouteID      string
	Bounds       Bounds
	CanAutoApply bool
	InitialTrim  int
}

// HostDriver abstracts audio injection and trim control so Run is testable
// without live network or speaker hardware.
type HostDriver interface {
	Begin()
	End()
	EnqueuePCM(targetKey string, pcm []byte)
	SetTrim(targetKey, session string, trimMS int, ttl time.Duration)
	RevertTrim(targetKey string, initialTrimMS int)
}

// Config configures one end-to-end auto-calibration run.
type Config struct {
	Direct       bool
	MicDeviceID  string
	MicBackend   audiocapture.Backend // nil uses real OS microphone
	PCOutputID   string
	PCOutputName string
	Targets      []Target // must include Target{Key: "PC"} plus >= 1 peer
	Rounds       int      // default 5 for baseline
	VerifyRounds int      // default 3 for post-apply check
	TurnMS       int      // default 450
	GuardMS      int      // default 200
	WarmupMS     int      // default 2000 active silence + 500 pilot
	OnStatus     func(msg string)
}

// Result captures measurements, solved trims, verification residuals, and warnings.
type Result struct {
	Direct             bool
	SessionID          string
	PCOutputID         string
	PCOutputName       string
	Baseline           map[string]DeviceResult
	Verified           map[string]DeviceResult
	ProfileBaselineMS  map[string]float64
	ProfileVerifiedMS  map[string]float64
	TrimsMS            map[string]int
	ProfileTrimsMS     map[string]int
	DeviceNames        map[string]string
	RouteIDs           map[string]string
	ManualOnly         []string
	TargetMS           float64
	MaxTrimMS          int
	EffectiveLatencyMS int
	LipSyncWarning     bool
	NeedsRouteConfirm  bool
	Improved           bool
	RolledBack         bool
}

// Run executes the complete calibration pipeline strictly in RAM:
// 1) Save initial trims and temporarily force baseline 0 ms.
// 2) Warm up wireless speakers with active silence + low-level pilot tone.
// 3) Record one continuous mono 48 kHz pass while injecting interleaved chirps.
// 4) Analyze per-device delays and solve earliest feasible common trims.
// 5) Temporarily apply solved trims and run a verification pass.
// 6) Roll back automatically on error, cancellation, or worse residual error.
func Run(ctx context.Context, driver HostDriver, cfg Config) (*Result, error) {
	if driver == nil || len(cfg.Targets) < 2 {
		return nil, ErrInvalidSchedule
	}
	var peers []string
	lead := SharedLeadMS
	if cfg.Direct {
		lead = DirectLeadMS
	}
	byKey := make(map[string]Target, len(cfg.Targets))
	for _, tg := range cfg.Targets {
		if tg.Key == "" {
			return nil, ErrInvalidSchedule
		}
		if cfg.Direct && tg.Key == DefaultPCID {
			tg.Bounds = Bounds{}
		}
		byKey[tg.Key] = tg
		if tg.Key != DefaultPCID {
			peers = append(peers, tg.Key)
		}
	}
	if _, ok := byKey[DefaultPCID]; !ok || len(peers) == 0 {
		return nil, fmt.Errorf("%w: target PC dan minimal satu HP diperlukan", ErrInvalidSchedule)
	}
	if cfg.Rounds <= 0 {
		cfg.Rounds = 5
	}
	if cfg.VerifyRounds <= 0 {
		cfg.VerifyRounds = 3
	}
	if cfg.TurnMS <= 0 {
		// Accommodate SharedLead (160 ms) + high-latency Bluetooth/wireless outputs
		// (e.g. XFW-M18 ~300-400 ms) + 40 ms chirp + mic capture buffer.
		cfg.TurnMS = 750
	}
	if cfg.GuardMS < 0 {
		cfg.GuardMS = 250
	}
	if cfg.WarmupMS <= 0 {
		cfg.WarmupMS = 2500
	}
	report := func(msg string) {
		if cfg.OnStatus != nil {
			cfg.OnStatus(msg)
		}
	}

	sessionID := NewProfileID()
	driver.Begin()
	committed := false
	rollback := func() {
		for _, tg := range cfg.Targets {
			driver.RevertTrim(tg.Key, tg.InitialTrim)
		}
	}
	defer func() {
		driver.End()
		if !committed {
			rollback()
		}
	}()

	// Step 1: force baseline 0 ms so negative clamp never biases L_base.
	report("Menyiapkan baseline 0 ms dan membangunkan speaker…")
	for _, tg := range cfg.Targets {
		if tg.CanAutoApply {
			driver.SetTrim(tg.Key, sessionID, 0, 45*time.Second)
		}
	}

	// Step 2 & 3: wake up wireless speakers (silence + pilot) then run baseline
	// interleaved measurement pass in one continuous RAM recording.
	ref := GenerateChirp(DefaultChirpConfig())
	chirpPCM := StereoPCM16(ref)
	pilotLen := min(500, cfg.WarmupMS/2)
	pilotPCM := StereoPCM16(GeneratePilot(Rate, 250, pilotLen, 0.03))
	turns, err := BuildSchedule(peers, cfg.Rounds, cfg.TurnMS, cfg.GuardMS)
	if err != nil {
		return nil, err
	}
	report("Membangunkan speaker dan mengukur tiap perangkat bergiliran…")
	rec, err := recordPass(ctx, driver, cfg, turns, chirpPCM, cfg.WarmupMS, pilotPCM)
	if err != nil {
		return nil, err
	}
	baseline, err := AnalyzeRecording(rec, ref, Rate, turns, min(cfg.Rounds, 5))
	rec = nil // release RAM promptly
	if err != nil {
		return nil, err
	}

	// Step 4: solve earliest feasible common trims.
	latencies := make(map[string]float64, len(baseline))
	bounds := make(map[string]Bounds, len(baseline))
	for key, r := range baseline {
		latencies[key] = r.RelativeMS
		bounds[key] = byKey[key].Bounds
	}
	plan, err := SolveTrims(latencies, bounds)
	if err != nil {
		if cfg.Direct && errors.Is(err, ErrNoCommonWindow) {
			return nil, fmt.Errorf("koreksi HP tidak cukup untuk menyamai speaker PC. Gunakan Sinkron PC + HP dengan Virtual Cable (%w)", err)
		}
		return nil, err
	}

	// Build result metadata.
	res := &Result{
		Direct:             cfg.Direct,
		SessionID:          sessionID,
		PCOutputID:         cfg.PCOutputID,
		PCOutputName:       cfg.PCOutputName,
		Baseline:           baseline,
		ProfileBaselineMS:  make(map[string]float64, len(plan.TrimsMS)),
		ProfileVerifiedMS:  make(map[string]float64, len(plan.TrimsMS)),
		TrimsMS:            plan.TrimsMS,
		ProfileTrimsMS:     make(map[string]int, len(plan.TrimsMS)),
		DeviceNames:        make(map[string]string, len(plan.TrimsMS)),
		RouteIDs:           make(map[string]string, len(plan.TrimsMS)),
		TargetMS:           plan.TargetMS,
		MaxTrimMS:          plan.MaxTrimMS,
		EffectiveLatencyMS: lead + max(0, plan.MaxTrimMS),
		LipSyncWarning:     lead+max(0, plan.MaxTrimMS) >= LipSyncWarnMS,
	}
	for key, trim := range plan.TrimsMS {
		tg := byKey[key]
		pid := tg.ProfileID
		if pid == "" {
			pid = key
		}
		res.ProfileTrimsMS[pid] = trim
		res.ProfileBaselineMS[pid] = baseline[key].RelativeMS
		res.DeviceNames[pid] = tg.Name
		res.RouteIDs[pid] = tg.RouteID
		if key != DefaultPCID && tg.RouteID == "" {
			res.NeedsRouteConfirm = true
		}
		if !tg.CanAutoApply {
			res.ManualOnly = append(res.ManualOnly, tg.Name)
		}
	}

	// Step 5: apply solved trims temporarily and verify if all peers support auto-apply.
	canVerifyAll := true
	for _, tg := range cfg.Targets {
		if !tg.CanAutoApply {
			canVerifyAll = false
			continue
		}
		driver.SetTrim(tg.Key, sessionID, plan.TrimsMS[tg.Key], 30*time.Second)
	}
	if !canVerifyAll {
		// Commit PC trim and report exact manual trims for legacy peers.
		res.Improved = true
		committed = true
		report("Sebagian perangkat perlu trim manual. Hasil belum diverifikasi.")
		return res, nil
	}

	report("Memverifikasi hasil kalibrasi…")
	vTurns, err := BuildSchedule(peers, cfg.VerifyRounds, cfg.TurnMS, cfg.GuardMS)
	if err != nil {
		return nil, err
	}
	// Give remote peers 1.2 s so their 500 ms heartbeat always applies CalCommand
	// and settles before the first verification chirp plays.
	vRec, err := recordPass(ctx, driver, cfg, vTurns, chirpPCM, 1200, nil)
	if err != nil {
		return nil, err
	}
	verified, err := AnalyzeRecording(vRec, ref, Rate, vTurns, min(cfg.VerifyRounds, 3))
	vRec = nil
	if err != nil {
		return nil, err
	}
	res.Verified = verified
	for key, v := range verified {
		pid := byKey[key].ProfileID
		if pid == "" {
			pid = key
		}
		res.ProfileVerifiedMS[pid] = v.RelativeMS
	}

	// One optional closed-loop fine-tune when residual error exceeds 5 ms
	// (e.g. Bluetooth output buffer shifting slightly between passes).
	if worstRelative(verified) > 5.0 {
		report("Menyesuaikan sisa selisih dan memverifikasi ulang…")
		refinedLat := make(map[string]float64, len(verified))
		for k, v := range verified {
			// True baseline latency at trim=0 is measured_relative - applied_trim.
			refinedLat[k] = v.RelativeMS - float64(plan.TrimsMS[k])
		}
		if rPlan, rErr := SolveTrims(refinedLat, bounds); rErr == nil {
			for _, tg := range cfg.Targets {
				driver.SetTrim(tg.Key, sessionID, rPlan.TrimsMS[tg.Key], 30*time.Second)
			}
			rRec, rErr := recordPass(ctx, driver, cfg, vTurns, chirpPCM, 1200, nil)
			if rErr != nil {
				return nil, rErr
			}
			rVer, rErr := AnalyzeRecording(rRec, ref, Rate, vTurns, min(cfg.VerifyRounds, 3))
			if rErr != nil {
				return nil, rErr
			}
			if worstRelative(rVer) < worstRelative(verified) {
				plan = rPlan
				verified = rVer
				res.TrimsMS = plan.TrimsMS
				res.Verified = verified
				for key, v := range verified {
					pid := byKey[key].ProfileID
					if pid == "" {
						pid = key
					}
					res.ProfileVerifiedMS[pid] = v.RelativeMS
				}
				res.TargetMS = plan.TargetMS
				res.MaxTrimMS = plan.MaxTrimMS
				res.EffectiveLatencyMS = lead + max(0, plan.MaxTrimMS)
				res.LipSyncWarning = res.EffectiveLatencyMS >= LipSyncWarnMS
				for key, trim := range plan.TrimsMS {
					pid := byKey[key].ProfileID
					if pid == "" {
						pid = key
					}
					res.ProfileTrimsMS[pid] = trim
				}
			} else {
				// Revert to the better first verification trims.
				for _, tg := range cfg.Targets {
					driver.SetTrim(tg.Key, sessionID, res.TrimsMS[tg.Key], 30*time.Second)
				}
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	baseWorst := worstRelative(baseline)
	verWorst := worstRelative(verified)
	if cfg.Direct && verWorst > 10 {
		return nil, fmt.Errorf("selisih setelah koreksi masih %.1f ms. Coba Sinkron PC + HP dengan Virtual Cable", verWorst)
	}
	res.Improved = verWorst <= baseWorst || verWorst <= 10.0
	if !res.Improved {
		res.RolledBack = true
		report("Hasil verifikasi memburuk; koreksi awal dipulihkan.")
		return res, nil
	}

	committed = true
	report("Kalibrasi terverifikasi. Simpan profil atau pulihkan bila perlu.")
	return res, nil
}

func worstRelative(m map[string]DeviceResult) float64 {
	worst := 0.0
	for k, r := range m {
		if k == DefaultPCID {
			continue
		}
		if v := math.Abs(r.RelativeMS); v > worst {
			worst = v
		}
	}
	return worst
}

func recordPass(ctx context.Context, driver HostDriver, cfg Config, turns []Turn, chirpPCM []byte, leadSilenceMS int, pilotPCM []byte) ([]float64, error) {
	if len(turns) == 0 {
		return nil, ErrInvalidSchedule
	}
	slotMS := cfg.TurnMS + cfg.GuardMS
	totalMS := leadSilenceMS + int(turns[len(turns)-1].ScheduledMS) + cfg.TurnMS + cfg.GuardMS + 200
	expectedSamples := totalMS * Rate / 1000

	var mu sync.Mutex
	buf := make([]float64, 0, expectedSamples+Rate/4)
	doneCh := make(chan error, 1)
	fullCh := make(chan struct{}, 1)

	rec, err := audiocapture.Open(audiocapture.Options{
		DeviceID:      cfg.MicDeviceID,
		Backend:       cfg.MicBackend,
		Format:        audiocapture.Format{SampleRate: Rate, Channels: 1},
		FrameDuration: 10 * time.Millisecond,
		HighPass:      true,
		OnSamples: func(samples []float32, _ audiocapture.FrameInfo) {
			mu.Lock()
			if len(buf) < expectedSamples {
				need := min(len(samples), expectedSamples-len(buf))
				for i := 0; i < need; i++ {
					buf = append(buf, float64(samples[i]))
				}
				if len(buf) >= expectedSamples {
					select {
					case fullCh <- struct{}{}:
					default:
					}
				}
			}
			mu.Unlock()
		},
		OnError: func(e error) {
			select {
			case doneCh <- e:
			default:
			}
		},
	})
	if err != nil {
		return nil, err
	}
	defer rec.Close()
	if err := rec.Start(); err != nil {
		return nil, err
	}

	var direct *directPass
	if cfg.Direct {
		output, ok := driver.(directOutput)
		if !ok {
			return nil, ErrInvalidSchedule
		}
		direct = prepareDirect(output, turns, leadSilenceMS, totalMS, chirpPCM, pilotPCM)
		defer direct.close()
	}
	// Queue warm-up silence/pilot followed immediately by the turn schedule.
	if leadSilenceMS > 0 {
		pilotSamples := len(pilotPCM) / 4
		leadSamples := leadSilenceMS * Rate / 1000
		if pilotSamples > 0 && pilotSamples < leadSamples {
			driver.EnqueuePCM("ALL", make([]byte, (leadSamples-pilotSamples)*4))
			driver.EnqueuePCM("ALL", pilotPCM)
		} else {
			driver.EnqueuePCM("ALL", make([]byte, leadSamples*4))
		}
	}
	chirpMS := len(chirpPCM) / 4 * 1000 / Rate
	padSamples := max(0, (slotMS-chirpMS)*Rate/1000)
	padPCM := make([]byte, padSamples*4)
	for _, turn := range turns {
		driver.EnqueuePCM(turn.Device, chirpPCM)
		if len(padPCM) > 0 {
			driver.EnqueuePCM("ALL", padPCM)
		}
	}

	if direct != nil {
		direct.play()
	}
	waitDur := time.Duration(totalMS+100) * time.Millisecond
	timer := time.NewTimer(waitDur)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case e := <-doneCh:
		return nil, e
	case <-fullCh:
	case <-timer.C:
	}

	if direct != nil {
		if err := direct.measure(turns); err != nil {
			return nil, err
		}
	}
	mu.Lock()
	out := make([]float64, len(buf))
	copy(out, buf)
	clear(buf)
	mu.Unlock()

	skip := leadSilenceMS * Rate / 1000
	if skip >= len(out) {
		return nil, errors.New("rekaman mikrofon terlalu pendek")
	}
	return out[skip:], nil
}
