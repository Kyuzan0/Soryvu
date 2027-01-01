package audio

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WinMM exposes individually addressable render devices, including paired
// Bluetooth speakers and USB sound cards, without changing the default output.
var winmm = windows.NewLazySystemDLL("winmm.dll")
var num = winmm.NewProc("waveOutGetNumDevs")
var caps = winmm.NewProc("waveOutGetDevCapsW")
var openOut = winmm.NewProc("waveOutOpen")
var prep = winmm.NewProc("waveOutPrepareHeader")
var unprep = winmm.NewProc("waveOutUnprepareHeader")
var send = winmm.NewProc("waveOutWrite")
var reset = winmm.NewProc("waveOutReset")
var closeOut = winmm.NewProc("waveOutClose")

type Output struct {
	ID   int
	Name string
}

func Outputs() []Output {
	n, _, _ := num.Call()
	var list []Output
	for i := 0; i < int(n); i++ {
		var c struct {
			Maker, Product     uint16
			Version            uint32
			Name               [32]uint16
			Formats            uint32
			Channels, Reserved uint16
			Support            uint32
		}
		if r, _, _ := caps.Call(uintptr(i), uintptr(unsafe.Pointer(&c)), unsafe.Sizeof(c)); r == 0 {
			list = append(list, Output{i, windows.UTF16ToString(c.Name[:])})
		}
	}
	return list
}

type header struct {
	Data             *byte
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}

// Retain unreleased buffers only if a faulty driver refuses reset and unprepare.
var retained sync.Map

type block struct {
	hdr header
	pcm [32768]byte
}
type Mirror struct {
	volume   atomic.Int32
	stopOnce sync.Once
	quit     chan struct{}
	done     chan error
}

func (m *Mirror) Volume(n int) { m.volume.Store(int32(min(100, max(0, n)))) }
func (m *Mirror) Stop() {
	m.stopOnce.Do(func() {
		close(m.quit)
	})
	// The worker owns its buffers and closes the device. A slow driver must
	// not stall the UI indefinitely while resetting an output.
	select {
	case <-m.done:
	case <-time.After(50 * time.Millisecond):
	}
}
func (m *Mirror) Result() <-chan error { return m.done }

func (s *Song) MirrorTo(out Output, offset time.Duration, level int) (*Mirror, error) {
	valid := false
	for _, d := range Outputs() {
		if d == out {
			valid = true
		}
	}
	if !valid {
		return nil, fmt.Errorf("speaker tidak tersedia")
	}
	var handle uintptr
	align := s.Channels * 2
	f := struct {
		Tag, Channels      uint16
		Rate, Bytes        uint32
		Align, Bits, Extra uint16
	}{1, s.Channels, s.Rate, s.Rate * uint32(align), align, 16, 0}
	code, _, _ := openOut.Call(uintptr(unsafe.Pointer(&handle)), uintptr(out.ID), uintptr(unsafe.Pointer(&f)), 0, 0, 0)
	if code != 0 {
		return nil, fmt.Errorf("speaker gagal dibuka (%d)", code)
	}
	m := &Mirror{quit: make(chan struct{}), done: make(chan error, 1)}
	m.Volume(level)
	start := max(0, min(len(s.PCM), int(offset.Seconds()*float64(s.Rate))*int(align)))
	go func() {
		m.done <- m.stream(handle, s.PCM[start:], int(s.Rate/40)*int(align))
		close(m.done)
	}()
	return m, nil
}
func (m *Mirror) stream(handle uintptr, pcm []byte, size int) error {
	// Device-owned buffers must remain stable until the driver releases them.
	var slots [4]*block
	var prepared [4]bool
	var pins [4]*runtime.Pinner
	call := func(p *windows.LazyProc, b *block) uintptr {
		r, _, _ := p.Call(handle, uintptr(unsafe.Pointer(&b.hdr)), unsafe.Sizeof(b.hdr))
		return r
	}
	defer func() {
		reset.Call(handle)
		for i, b := range slots {
			if b == nil {
				continue
			}
			if prepared[i] && call(unprep, b) != 0 {
				retained.Store(b, pins[i])
				continue
			} // Do not free memory still owned by a driver.
			pins[i].Unpin()
		}
		closeOut.Call(handle)
	}()
	for i := range slots {
		if size < 1 || size > len(block{}.pcm) {
			return fmt.Errorf("format tidak didukung")
		}
		slots[i] = new(block)
		pins[i] = new(runtime.Pinner)
		pins[i].Pin(slots[i])
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	last := time.Now()
	for i, active := 0, 0; len(pcm) > 0 || active > 0; i = (i + 1) % len(slots) {
		select {
		case <-m.quit:
			return nil
		default:
		}
		b := slots[i]
		if prepared[i] {
			for atomic.LoadUint32(&b.hdr.Flags)&1 == 0 {
				select {
				case <-m.quit:
					return nil
				case <-ticker.C:
				}
				if time.Since(last) > 3*time.Second {
					return fmt.Errorf("speaker tidak merespons")
				}
			}
			last = time.Now()
			if call(unprep, b) != 0 {
				return fmt.Errorf("buffer tertahan")
			}
			prepared[i] = false
			active--
		}
		if len(pcm) == 0 {
			continue
		}
		n := min(len(pcm), size)
		v := int(m.volume.Load())
		for j := 0; j < n; j += 2 {
			a := int16(binary.LittleEndian.Uint16(pcm[j:]))
			binary.LittleEndian.PutUint16(b.pcm[j:], uint16(int(a)*v/100))
		}
		pcm = pcm[n:]
		b.hdr = header{Data: &b.pcm[0], Length: uint32(n)}
		if call(prep, b) != 0 {
			return fmt.Errorf("buffer tidak tersedia")
		}
		prepared[i] = true
		active++
		if call(send, b) != 0 {
			return fmt.Errorf("speaker terputus")
		}
	}
	return nil
}
