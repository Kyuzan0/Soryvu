package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"soryvu/internal/audio"
)

func generate(path string) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	b := audio.Demo()
	const length = 600 * 48000 * 4
	binary.LittleEndian.PutUint32(b[4:], length+36)
	binary.LittleEndian.PutUint32(b[40:], length)
	if _, e = f.Write(b[:44]); e == nil {
		for i := 0; i < 50; i++ {
			if _, e = f.Write(b[44:]); e != nil {
				break
			}
		}
	}
	return errors.Join(e, f.Close())
}

// Estimate the envelope center of each isolated pulse, without relying on
// equal gain in the two microphone channels.
func centers(t audio.Track, c int) []float64 {
	step := int(t.Rate / 1000)
	energy := make([]float64, 0, len(t.PCM)/(4*step))
	peak := 0.0
	for i := 0; i+4*step <= len(t.PCM); i += 4 * step {
		var sum float64
		for j := 0; j < step; j++ {
			x := float64(int16(binary.LittleEndian.Uint16(t.PCM[i+4*j+c*2:])))
			sum += x * x
		}
		peak = max(peak, sum)
		energy = append(energy, sum)
	}
	var out []float64
	ms := float64(step) * 1000 / float64(t.Rate)
	for i := 0; i < len(energy); i++ {
		if energy[i] <= peak*.05 {
			continue
		}
		end := min(len(energy), i+int(230/ms))
		weight, total := 0., 0.
		for j := i; j < end; j++ {
			if energy[j] > peak*.05 {
				total += energy[j]
				weight += float64(j) * energy[j]
			}
		}
		out = append(out, weight/total*ms)
		i += int(550 / ms)
	}
	return out
}

type stats struct {
	N                         int
	P95, Worst, Drift, Median float64
}

func compare(t audio.Track) (stats, error) {
	if t.Channels != 2 {
		return stats{}, errors.New("rekaman harus stereo")
	}
	l, r := centers(t, 0), centers(t, 1)
	if len(l) != len(r) || len(l) < 2 {
		return stats{}, fmt.Errorf("pulsa tidak lengkap, kiri %d kanan %d", len(l), len(r))
	}
	d := make([]float64, len(l))
	abs := make([]float64, len(l))
	for i := range l {
		d[i] = r[i] - l[i]
		abs[i] = math.Abs(d[i])
		if abs[i] >= 500 || i > 0 && (math.Abs(l[i]-l[i-1]-1000) > 150 || math.Abs(r[i]-r[i-1]-1000) > 150) {
			return stats{}, errors.New("jarak pulsa tidak valid")
		}
	}
	drift := d[len(d)-1] - d[0]
	sort.Float64s(d)
	sort.Float64s(abs)
	return stats{len(l), abs[int(math.Ceil(float64(len(l))*.95))-1], abs[len(l)-1], drift, d[len(l)/2]}, nil
}
func main() {
	out := flag.String("generate", "", "Buat WAV uji 10 menit")
	input := flag.String("measure", "", "WAV stereo dua mikrofon")
	flag.Parse()
	if *out != "" {
		if e := generate(*out); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	if *input == "" {
		flag.Usage()
		os.Exit(2)
	}
	tr, e := audio.Load(*input)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	s, e := compare(tr)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	fmt.Printf("Pulsa %d/600 | p95 %.2f ms | maks %.2f ms | drift %+.2f ms | kanan - kiri %+.2f ms\n", s.N, s.P95, s.Worst, s.Drift, s.Median)
	if s.N == 600 {
		correction := int(math.Round(-s.Median))
		fmt.Printf("Koreksi relatif penerima %+d ms (trim dari nol %+d ms)\n", correction, max(-10, min(350, correction)))
		if correction < -10 || correction > 350 {
			fmt.Println("Di luar jangkauan trim. Sesuaikan keluaran yang lebih awal dan ukur ulang.")
		}
	}
	if s.N != 600 || s.P95 > 20 {
		os.Exit(1)
	}
}
