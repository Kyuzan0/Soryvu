// Package calibrate provides pure-Go single-microphone acoustic delay
// estimation and multi-speaker trim solving for Soryvu v0.6.0 auto-calibration.
// All audio processing operates strictly in RAM with zero external dependencies.
package calibrate

import (
	"encoding/binary"
	"errors"
	"math"
	"math/cmplx"
)

const (
	// Rate matches Soryvu's live streaming PCM sample rate.
	Rate = 48000

	// Default chirp sweep parameters suited for laptop mics, phone
	// microspeakers, and external Bluetooth/desktop speakers.
	DefaultStartHz    = 500.0
	DefaultEndHz      = 6000.0
	DefaultDurationMS = 40
	DefaultAmplitude  = 0.25

	// Minimum signal quality thresholds for accepting a chirp detection.
	minEnergyRMS    = 1e-4
	minNormScore    = 0.30
	minPSR          = 4.5
	maxClipFraction = 0.01
	clipThreshold   = 0.99
	ambiguousRatio  = 0.88
	ambiguousGapMS  = 5.0
)

var (
	ErrEmptySignal     = errors.New("sinyal terlalu pendek atau kosong")
	ErrSilent          = errors.New("tidak ada sinyal terdeteksi (terlalu pelan)")
	ErrClipped         = errors.New("rekaman mengalami clipping; turunkan volume atau jauhkan mikrofon")
	ErrLowConfidence   = errors.New("korelasi pulsa terlalu lemah atau tertutupi derau")
	ErrAmbiguousPulse  = errors.New("terdeteksi lebih dari satu puncak pulsa yang mirip")
	ErrNoCommonWindow  = errors.New("rentang koreksi perangkat tidak memiliki irisan yang sama")
	ErrTooFewPulses    = errors.New("jumlah pulsa valid belum cukup")
	ErrInvalidSchedule = errors.New("jadwal kalibrasi tidak valid")
)

// ChirpConfig configures a logarithmic sine sweep reference signal.
type ChirpConfig struct {
	Rate       int
	StartHz    float64
	EndHz      float64
	DurationMS int
	Amplitude  float64
}

// DefaultChirpConfig returns Soryvu's default 48 kHz calibration chirp.
func DefaultChirpConfig() ChirpConfig {
	return ChirpConfig{
		Rate:       Rate,
		StartHz:    DefaultStartHz,
		EndHz:      DefaultEndHz,
		DurationMS: DefaultDurationMS,
		Amplitude:  DefaultAmplitude,
	}
}

func (c ChirpConfig) normalized() ChirpConfig {
	if c.Rate <= 0 {
		c.Rate = Rate
	}
	if c.StartHz <= 0 {
		c.StartHz = DefaultStartHz
	}
	if c.EndHz <= c.StartHz {
		c.EndHz = max(c.StartHz*2, DefaultEndHz)
	}
	if c.DurationMS <= 0 {
		c.DurationMS = DefaultDurationMS
	}
	if c.Amplitude <= 0 || c.Amplitude > 1 {
		c.Amplitude = DefaultAmplitude
	}
	return c
}

// GenerateChirp returns a Hann-tapered logarithmic sine sweep in [-Amplitude, Amplitude].
func GenerateChirp(cfg ChirpConfig) []float64 {
	cfg = cfg.normalized()
	n := cfg.Rate * cfg.DurationMS / 1000
	if n < 8 {
		n = 8
	}
	dur := float64(n) / float64(cfg.Rate)
	k := math.Log(cfg.EndHz / cfg.StartHz)
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(cfg.Rate)
		phase := 2 * math.Pi * cfg.StartHz * dur / k * (math.Exp(k*t/dur) - 1)
		// Smooth cosine taper over 10% at each edge prevents speaker clicks.
		win := 1.0
		edge := max(1, n/10)
		if i < edge {
			win = 0.5 * (1 - math.Cos(math.Pi*float64(i)/float64(edge)))
		} else if i >= n-edge {
			win = 0.5 * (1 - math.Cos(math.Pi*float64(n-1-i)/float64(edge)))
		}
		out[i] = cfg.Amplitude * win * math.Sin(phase)
	}
	return out
}

// GeneratePilot returns a low-level sine tone suitable for waking wireless
// speakers and stabilizing audio buffers before the first measurement chirp.
func GeneratePilot(rate int, freqHz float64, durationMS int, amplitude float64) []float64 {
	if rate <= 0 {
		rate = Rate
	}
	if freqHz <= 0 {
		freqHz = 250
	}
	if durationMS <= 0 {
		durationMS = 500
	}
	if amplitude <= 0 || amplitude > 0.25 {
		amplitude = 0.03
	}
	n := rate * durationMS / 1000
	out := make([]float64, n)
	edge := max(1, min(n/4, rate/100))
	for i := 0; i < n; i++ {
		win := 1.0
		if i < edge {
			win = 0.5 * (1 - math.Cos(math.Pi*float64(i)/float64(edge)))
		} else if i >= n-edge {
			win = 0.5 * (1 - math.Cos(math.Pi*float64(n-1-i)/float64(edge)))
		}
		out[i] = amplitude * win * math.Sin(2*math.Pi*freqHz*float64(i)/float64(rate))
	}
	return out
}

// StereoPCM16 converts mono float64 samples in [-1, 1] to interleaved 16-bit
// little-endian stereo PCM bytes matching Soryvu's live streaming format.
func StereoPCM16(mono []float64) []byte {
	out := make([]byte, len(mono)*4)
	for i, s := range mono {
		if s > 1 {
			s = 1
		} else if s < -1 {
			s = -1
		}
		v := uint16(int16(math.Round(s * 32767)))
		binary.LittleEndian.PutUint16(out[4*i:], v)
		binary.LittleEndian.PutUint16(out[4*i+2:], v)
	}
	return out
}

// Detection holds the estimated arrival time and quality metrics for one chirp.
type Detection struct {
	LagSamples float64
	LagMS      float64
	Score      float64 // normalized peak correlation [0..1]
	PSR        float64 // peak-to-RMS ratio outside the main lobe
}

// EstimateDelay locates ref inside rec using FFT-accelerated normalized
// cross-correlation with parabolic sub-sample peak refinement.
func EstimateDelay(rec, ref []float64, rate int) (Detection, error) {
	if rate <= 0 {
		rate = Rate
	}
	if len(ref) < 8 || len(rec) < len(ref) {
		return Detection{}, ErrEmptySignal
	}

	var recSq float64
	clipped := 0
	for _, x := range rec {
		ax := math.Abs(x)
		if ax >= clipThreshold {
			clipped++
		}
		recSq += x * x
	}
	if float64(clipped)/float64(len(rec)) > maxClipFraction {
		return Detection{}, ErrClipped
	}
	if math.Sqrt(recSq/float64(len(rec))) < minEnergyRMS {
		return Detection{}, ErrSilent
	}

	var refEnergy float64
	for _, y := range ref {
		refEnergy += y * y
	}
	if refEnergy <= 1e-12 {
		return Detection{}, ErrEmptySignal
	}

	// Cross-correlate rec with ref via FFT: IFFT(FFT(rec) * conj(FFT(ref))).
	lags := len(rec) - len(ref) + 1
	nfft := nextPow2(len(rec) + len(ref))
	fa := make([]complex128, nfft)
	fb := make([]complex128, nfft)
	for i, x := range rec {
		fa[i] = complex(x, 0)
	}
	for i, y := range ref {
		fb[i] = complex(y, 0)
	}
	fft(fa, false)
	fft(fb, false)
	for i := range fa {
		fa[i] *= cmplx.Conj(fb[i])
	}
	fft(fa, true)

	// Prefix sums of rec^2 enable O(1) exact local energy normalization per lag.
	prefix := make([]float64, len(rec)+1)
	for i, x := range rec {
		prefix[i+1] = prefix[i] + x*x
	}

	corr := make([]float64, lags)
	bestIdx := 0
	bestAbs := 0.0
	for i := 0; i < lags; i++ {
		c := math.Abs(real(fa[i]))
		corr[i] = c
		if c > bestAbs {
			bestAbs = c
			bestIdx = i
		}
	}

	winEnergy := prefix[bestIdx+len(ref)] - prefix[bestIdx]
	denom := math.Sqrt(max(1e-18, winEnergy*refEnergy))
	score := bestAbs / denom
	if score < minNormScore {
		return Detection{}, ErrLowConfidence
	}

	// Measure noise floor (RMS) and strongest competing peak outside ±5 ms.
	guard := max(1, int(ambiguousGapMS*float64(rate)/1000))
	var bgSq float64
	bgCount := 0
	second := 0.0
	for i, c := range corr {
		if i >= bestIdx-guard && i <= bestIdx+guard {
			continue
		}
		bgSq += c * c
		bgCount++
		if c > second {
			second = c
		}
	}
	psr := math.Inf(1)
	if bgCount > 0 {
		rms := math.Sqrt(bgSq / float64(bgCount))
		if rms > 0 {
			psr = bestAbs / rms
		}
	}
	if psr < minPSR {
		return Detection{}, ErrLowConfidence
	}
	if second > ambiguousRatio*bestAbs {
		return Detection{}, ErrAmbiguousPulse
	}

	// Parabolic interpolation around bestIdx for sub-sample precision.
	lag := float64(bestIdx)
	if bestIdx > 0 && bestIdx < lags-1 {
		y0, y1, y2 := corr[bestIdx-1], corr[bestIdx], corr[bestIdx+1]
		if d := y0 - 2*y1 + y2; math.Abs(d) > 1e-12 {
			delta := 0.5 * (y0 - y2) / d
			if delta > -1 && delta < 1 {
				lag += delta
			}
		}
	}

	return Detection{
		LagSamples: lag,
		LagMS:      lag * 1000 / float64(rate),
		Score:      score,
		PSR:        psr,
	}, nil
}

func nextPow2(n int) int {
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

// fft performs an in-place iterative radix-2 Cooley-Tukey FFT.
func fft(a []complex128, invert bool) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		ang := 2 * math.Pi / float64(length)
		if !invert {
			ang = -ang
		}
		wlen := cmplx.Exp(complex(0, ang))
		half := length >> 1
		for i := 0; i < n; i += length {
			w := complex(1, 0)
			for j := 0; j < half; j++ {
				u := a[i+j]
				v := a[i+j+half] * w
				a[i+j] = u + v
				a[i+j+half] = u - v
				w *= wlen
			}
		}
	}
	if invert {
		inv := complex(1/float64(n), 0)
		for i := range a {
			a[i] *= inv
		}
	}
}
