package lan

import (
	"context"
	"errors"
	"github.com/egoist/mygo/plugins/audiocapture"
	"io"
	"strings"
	"sync"
	"time"
)

func (h *Host) Capture() (func(), <-chan error, error) { return h.StartCapture(nil) }

// Only a separate, virtual render endpoint may feed the local monitor.
func cableSource() (string, error) {
	devices, e := audiocapture.Devices()
	if e != nil {
		return "", e
	}
	var cable string
	physical := false
	for _, d := range devices {
		if d.Kind != audiocapture.KindSystem {
			continue
		}
		if d.IsDefault && !strings.Contains(d.Name, "VB-Audio Virtual Cable") {
			physical = true
		}
		if strings.HasPrefix(d.Name, "CABLE Input (VB-Audio Virtual Cable)") && !d.IsDefault {
			cable = d.ID
		}
	}
	if !physical || cable == "" {
		return "", errors.New("Pilih speaker fisik sebagai default Windows dan aktifkan VB-CABLE.")
	}
	return cable, nil
}
func (h *Host) StartCapture(local *Receiver) (func(), <-chan error, error) {
	opts := audiocapture.Options{SystemAudio: true, Format: audiocapture.PresetStudio, FrameDuration: LiveBlock}
	if local != nil {
		id, e := cableSource()
		if e != nil {
			return nil, nil, e
		}
		opts.DeviceID = id
	}
	rec, e := audiocapture.Open(opts)
	if e != nil {
		return nil, nil, e
	}
	if e = rec.Start(); e != nil {
		rec.Close()
		return nil, nil, e
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.beginLive(local != nil)
	done := make(chan error, 1)
	// Fence packet publication only. Driver and mixer cleanup can take much
	// longer and must not block the window or reset a later broadcast.
	var publish sync.Mutex
	if local != nil {
		go func() {
			tick := time.NewTicker(400 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					d, e := audiocapture.SystemDevice()
					if e != nil || !d.IsDefault || d.ID == opts.DeviceID {
						cancel()
						rec.RequestStop()
						return
					}
				}
			}
		}()
	}
	go func() {
		defer cancel()
		defer rec.Close()
		monitor := playback{localMonitor: true}
		defer monitor.close()
		reader := rec.PCM16Reader(ctx)
		b := make([]byte, LiveBytes)
		for {
			if _, e := io.ReadFull(reader, b); e != nil {
				done <- e
				return
			}
			publish.Lock()
			if ctx.Err() != nil {
				publish.Unlock()
				done <- ctx.Err()
				return
			}
			target, _ := h.nextCapturePCM(b)
			packet := h.pushWithTarget(b, time.Now(), target)
			publish.Unlock()
			if local != nil && packet.Seq > 0 {
				local.Channel(h.LocalChannel())
				monitor.feed(local, maskPacketFor(packet, CalTargetPC), 0)
			}
		}
	}()
	return sync.OnceFunc(func() {
		cancel()
		if local != nil {
			local.SetPaused(true)
		}
		rec.RequestStop()
		publish.Lock()
		h.Idle()
		publish.Unlock()
	}), done, nil
}
