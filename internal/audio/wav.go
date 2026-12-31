package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
)

type Track struct {
	PCM, WAV []byte
	Rate     uint32
	Channels uint16
}

func (t Track) Duration() float64 { return float64(len(t.PCM)) / float64(t.Rate*uint32(t.Channels)*2) }

var invalid = errors.New("Gunakan WAV PCM 16-bit mono atau stereo, 8–192 kHz")

const maxSize = 128 << 20

func Load(path string) (Track, error) {
	f, e := os.Open(path)
	if e != nil {
		return Track{}, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return Track{}, e
	}
	if !info.Mode().IsRegular() || info.Size() < 12 {
		return Track{}, invalid
	}
	if info.Size() > maxSize {
		return Track{}, errors.New("Batas ukuran WAV 128 MiB")
	}
	b := make([]byte, int(info.Size()))
	if _, e = io.ReadFull(f, b); e != nil {
		return Track{}, e
	}
	return parse(b)
}
func parse(b []byte) (Track, error) {
	t := Track{WAV: b}
	le := binary.LittleEndian
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || int(le.Uint32(b[4:])) != len(b)-8 {
		return Track{}, invalid
	}
	for b = b[12:]; len(b) > 0; {
		if len(b) < 8 {
			return Track{}, invalid
		}
		n := int(le.Uint32(b[4:]))
		padded := n + n%2
		if n < 0 || padded < 0 || padded > len(b)-8 {
			return Track{}, invalid
		}
		v := b[8 : 8+n]
		switch string(b[:4]) {
		case "fmt ":
			if n < 16 || t.Rate != 0 || le.Uint16(v) != 1 || le.Uint16(v[14:]) != 16 {
				return Track{}, invalid
			}
			t.Channels = le.Uint16(v[2:])
			t.Rate = le.Uint32(v[4:])
			if (t.Channels != 1 && t.Channels != 2) || t.Rate < 8000 || t.Rate > 192000 || le.Uint16(v[12:]) != 2*t.Channels || le.Uint32(v[8:]) != 2*uint32(t.Channels)*t.Rate {
				return Track{}, invalid
			}
		case "data":
			if t.PCM != nil {
				return Track{}, invalid
			}
			t.PCM = v
		}
		b = b[8+padded:]
	}
	if t.Rate == 0 || len(t.PCM) == 0 || len(t.PCM)%int(2*t.Channels) != 0 {
		return Track{}, invalid
	}
	return t, nil
}
