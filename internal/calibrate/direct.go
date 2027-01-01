package calibrate

import (
	"encoding/binary"
	"fmt"
)

// A direct pass sends the PC turns through Windows' real output. The stream
// replaces loopback with the scheduled phone turns, preventing a second copy.
type directOutput interface {
	ReferenceWindows([][]float64)
	PlayReference([]float32) func()
}

type directPass struct {
	output  directOutput
	samples []float32
	windows [][]float64
	stop    func()
}

func prepareDirect(output directOutput, turns []Turn, lead, total int, chirp, pilot []byte) *directPass {
	p := &directPass{output: output, samples: make([]float32, total*Rate/1000)}
	put := func(start int, pcm []byte) {
		for i := 0; i < len(pcm)/4 && start+i < len(p.samples); i++ {
			p.samples[start+i] = float32(int16(binary.LittleEndian.Uint16(pcm[i*4:]))) / 32768
		}
	}
	if len(pilot) > 0 {
		put(max(0, lead*Rate/1000-len(pilot)/4), pilot)
	}
	for _, turn := range turns {
		if turn.Device != DefaultPCID {
			continue
		}
		put((lead+int(turn.ScheduledMS))*Rate/1000, chirp)
		p.windows = append(p.windows, make([]float64, min(400, int(turn.WindowMS))*Rate/1000))
	}
	output.ReferenceWindows(p.windows)
	return p
}

func (p *directPass) play() { p.stop = p.output.PlayReference(p.samples) }
func (p *directPass) close() {
	if p.output != nil {
		p.output.ReferenceWindows(nil)
		p.output = nil
	}
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
}

func (p *directPass) measure(turns []Turn) error {
	p.close()
	ref := GenerateChirp(DefaultChirpConfig())
	n := 0
	for i, t := range turns {
		if t.Device != DefaultPCID {
			continue
		}
		d, err := EstimateDelay(p.windows[n], ref, Rate)
		clear(p.windows[n])
		if err != nil {
			return fmt.Errorf("pulsa PC tidak terbaca di audio Windows. Periksa output default, jeda audio lain, lalu ulangi (%w)", err)
		}
		turns[i].referenceMS = d.LagMS
		n++
	}
	return nil
}
