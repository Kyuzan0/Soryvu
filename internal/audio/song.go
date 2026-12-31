package audio

import (
	"bytes"
	"encoding/binary"
	"github.com/egoist/mygo/audio"
	"math"
)

type Song struct {
	PCM      []byte
	Player   *audio.Player
	Peaks    [96]float32
	Rate     uint32
	Channels uint16
}

func Open(path string) (*Song, error) {
	t, e := Load(path)
	if e != nil {
		return nil, e
	}
	return fromTrack(t)
}
func fromTrack(t Track) (*Song, error) {
	p, e := audio.OpenStream(bytes.NewReader(t.WAV))
	if e != nil {
		return nil, e
	}
	song := &Song{PCM: t.PCM, Player: p.SetPrimary(true), Rate: t.Rate, Channels: t.Channels}
	for i := 0; i < len(t.PCM); i += 2 {
		v := float32(math.Abs(float64(int16(binary.LittleEndian.Uint16(t.PCM[i:]))) / 32768))
		j := int(int64(i) * int64(len(song.Peaks)) / int64(len(t.PCM)))
		song.Peaks[j] = max(song.Peaks[j], v)
	}
	return song, nil
}

// Demo creates a quiet, generated stereo calibration pulse, one per second.
func Demo() []byte {
	const rate = 48000
	b := make([]byte, 44+rate*4*12)
	put := binary.LittleEndian.PutUint32
	copy(b, "RIFF")
	put(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	put(b[16:], 16)
	b[20] = 1
	b[22] = 2
	put(b[24:], rate)
	put(b[28:], rate*4)
	b[32] = 4
	b[34] = 16
	copy(b[36:], "data")
	put(b[40:], uint32(len(b)-44))
	for i := 0; i < rate*12; i++ {
		x := float64(i%rate) / rate
		if x >= 0.18 {
			continue
		}
		v := uint16(int16(2800 * math.Sin(2*math.Pi*660*x) * math.Sin(math.Pi*x/0.18)))
		for c := 0; c < 2; c++ {
			binary.LittleEndian.PutUint16(b[44+i*4+c*2:], v)
		}
	}
	return b
}

func Calibration() (*Song, error) {
	t, e := parse(Demo())
	if e != nil {
		return nil, e
	}
	return fromTrack(t)
}
