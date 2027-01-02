package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"soryvu/internal/audio"
	"soryvu/internal/lan"
	"soryvu/mobile/playbackcapture"
)

func (m *mobile) openHost() {
	if m.receiver != nil || m.host != nil {
		return
	}
	ips := lan.Addresses()
	if len(ips) == 0 {
		m.setStatus("warning", "Tidak ada alamat LAN privat")
		return
	}
	h, e := lan.Listen(ips[0])
	if e != nil {
		m.setStatus("error", "Host tidak dapat dimulai")
		return
	}
	m.clearSearch()
	m.host = h
	m.hosting.Set(true)

	m.setStatus("info", "Host aktif · Pilih Audio HP atau WAV setelah speaker terhubung")
	m.hostTick()
}

func (m *mobile) decide(allow bool) {
	if m.host != nil && m.pending.Code != "" {
		m.host.Decide(m.pending.Code, allow)
		m.hostTick()
	}
}

func (m *mobile) startAppCapture() {
	if m.host == nil || m.receiver != nil || m.capturing.Peek() || m.captureStarting {
		return
	}
	if !m.captureSupported.Peek() {
		m.setStatus("warning", "Siaran audio HP memerlukan Android 10 (API 29) ke atas. Gunakan Host WAV.")
		return
	}
	// Ensure WAV playback and live capture never run simultaneously.
	m.stopTrack()
	m.captureStarting = true
	m.captureGen++
	gen := m.captureGen
	m.setStatus("info", "Setujui izin audio dan proyeksi layar untuk mulai menyiarkan…")

	sid := fmt.Sprintf("capture-%d", gen)
	m.captureSession = sid
	go func() {
		_, err := playbackcapture.Start(sid, m.receiveCaptureChunk, m.receiveCaptureState)
		mygo.RunOnMain(func() {
			if gen != m.captureGen || m.host == nil {
				if err == nil {
					go playbackcapture.Stop(sid)
				}
				return
			}
			m.captureStarting = false
			if err != nil {
				m.captureSession = ""
				m.setStatus("warning", "Siaran tidak dapat dimulai: "+err.Error())
				return
			}
			m.liveElapsed = 0
			m.elapsed.Set("00:00")
			m.resumeLive()
			m.capturing.Set(true)
			m.setStatus("info", "Menunggu sinyal audio dari aplikasi yang mengizinkan capture…")
		})
	}()
}

func (m *mobile) resumeLive() {
	if m.captureTiming.Peek() == 0 {
		m.host.LiveMobile()
	} else {
		m.host.Live()
	}
	m.capturePump = newCapturePump(m.captureSession, m.host)
	m.liveSince = time.Now()
	m.livePaused.Set(false)
}

func (m *mobile) liveAction() string {
	if m.livePaused.Get() {
		return "Lanjut"
	}
	return "Jeda"
}

// Pause LAN output while retaining the system projection permission.
// Detaching the pump discards incoming audio and partial blocks until resume.
func (m *mobile) toggleLive() {
	if m.host == nil || !m.capturing.Peek() {
		return
	}
	if m.livePaused.Peek() {
		m.resumeLive()
		m.setStatus("info", "Menunggu sinyal audio…")
		return
	}
	m.liveElapsed += time.Since(m.liveSince)
	m.capturePump.Stop()
	m.capturePump = nil
	m.host.Idle()
	m.captureStatsText.Set("")
	m.livePaused.Set(true)
	m.setStatus("info", "Siaran dijeda. Izin rekam sistem masih aktif.")
}

// MyGo delivers native events on the main thread. Never request playback
// audio focus here: the source app must keep playing during capture.
func (m *mobile) receiveCaptureChunk(chunk playbackcapture.Chunk) {
	if p := m.capturePump; p != nil {
		p.Enqueue(chunk)
	}
}

func (m *mobile) receiveCaptureState(ev playbackcapture.StateEvent) {
	if ev.Session != "" && ev.Session == m.captureSession && ev.State == "stopped" {
		m.finishCaptureStop(m.captureGen, ev.Reason)
	}
}

func (m *mobile) stopAppCapture() {
	m.captureGen++
	m.captureStarting = false
	sid := m.captureSession
	pump := m.capturePump
	m.captureSession = ""
	m.capturePump = nil
	m.capturing.Set(false)
	m.captureStatsText.Set("")
	if pump != nil {
		pump.Stop()
	}
	if sid != "" {
		go playbackcapture.Stop(sid)
	}
	if m.host != nil && m.track == nil {
		m.host.Idle()
	}
	if m.announced && m.track == nil {
		mygo.NowPlaying.Clear()
		m.announced = false
	}
}

func (m *mobile) finishCaptureStop(gen int, reason string) {
	if gen != m.captureGen {
		return
	}
	m.stopAppCapture()
	switch reason {
	case "revoked":
		m.setStatus("warning", "Izin capture dicabut oleh sistem. Siaran dihentikan.")
	case "notification":
		m.setStatus("info", "Siaran audio HP dihentikan dari notifikasi.")
	case "readError":
		m.setStatus("error", "Pembacaan audio terhenti. Mulai ulang siaran bila diperlukan.")
	default:
		m.setStatus("info", "Siaran audio HP dihentikan.")
	}
}

// Watch runs once at mount with a zero previous value.
func shouldUpdatePeerChannel(current, previous, next int) bool {
	return next != current && next != previous
}

func (m *mobile) setPeerChannel(code string, ch int) {
	if m.host == nil {
		return
	}
	m.host.SetPeerChannel(code, ch)
	m.hostTick()
}

func (m *mobile) forgetHostPeer(code string) {
	if m.host == nil {
		return
	}
	m.host.ForgetPeer(code)
	m.hostTick()
}

func (m *mobile) hostTick() {
	h := m.host
	m.visible.Set(h.Visible())
	p, n := h.Peers()
	m.pending = p
	m.hasPending.Set(p.Code != "")
	m.hostInfo.Set(fmt.Sprintf("%s\n#%s\n%d speaker | %s %s", h.URL, h.Pin, n, p.IP, p.Code))
	peers := h.ActivePeers()
	if !slices.Equal(*m.activePeers.Peek(), peers) {
		m.activePeers.Set(&peers)
	}

	if m.capturing.Peek() && m.capturePump != nil {
		st := m.capturePump.Stats()
		if st.Blocks > 0 {
			if h.HasSignal() {
				m.setStatus("success", "Menyiarkan audio HP ke speaker LAN")
			} else {
				m.setStatus("info", "Menunggu sinyal audio… (hening tidak selalu berarti diblokir)")
			}
			m.captureStatsText.Set(fmt.Sprintf("Blok: %d · Drop: %d · Drift maks: %.1f ms", st.Blocks, st.Drops, st.MaxDriftMS))
		}
		return
	}

	if m.track == nil || m.start.IsZero() || time.Now().Before(m.start) {
		return
	}
	if m.track.Player.Err() != nil {
		m.stopTrack()
		m.setStatus("error", "Gagal memutar WAV. Pilih berkas lain.")
		return
	}
	if !m.track.Player.Playing() {
		m.stopTrack()
		m.setStatus("info", "Pemutaran berakhir")
		return
	}
	h.Observe(time.Now(), m.track.Player.Position())
}

func (m *mobile) pickTrack() {
	paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Pilih WAV", Filters: []mygo.FileFilter{{Name: "WAV", Extensions: []string{"wav"}}}})
	if e != nil {
		m.setStatus("error", "Pemilih WAV tidak tersedia")
		return
	}
	if len(paths) == 0 || m.host == nil {
		return
	}
	song, e := audio.Open(paths[0])
	if e != nil {
		m.setStatus("error", "Gunakan WAV PCM 16-bit hingga 128 MiB")
		return
	}
	// Switching to WAV cleanly stops live app capture to prevent echo.
	if m.capturing.Peek() || m.captureStarting {
		m.stopAppCapture()
	}
	m.stopTrack()
	m.track = song
	m.trackOpen.Set(true)
	song.Player.SetVolume(m.volume.Peek())
	m.resumeTrack()
}

func (m *mobile) resumeTrack() {
	if m.track == nil || !m.start.IsZero() || m.capturing.Peek() {
		return
	}
	song := m.track
	at := time.Now().Add(lan.Lead)
	m.start = at
	m.playing.Set(true)
	m.host.File(song.PCM, int(song.Rate), int(song.Channels), at, song.Player.Position())
	m.setStatus("info", "Menyiapkan WAV")
	time.AfterFunc(time.Until(at), func() {
		mygo.RunOnMain(func() {
			if m.start != at || m.track != song {
				return
			}
			song.Player.Play()
			m.setStatus("success", "Menyiarkan WAV")
			m.announced = true
			mygo.NowPlaying.Set(mygo.NowPlayingInfo{Title: "Soryvu", Artist: "Host WAV", State: mygo.PlaybackPlaying})
		})
	})
}

func (m *mobile) pauseTrack() {
	if m.track == nil || m.start.IsZero() {
		return
	}
	m.start = time.Time{}
	m.playing.Set(false)
	m.track.Player.Pause()
	m.host.Idle()
	m.setStatus("info", "WAV dijeda")
	if m.announced {
		mygo.NowPlaying.SetPlayback(mygo.PlaybackPaused, 0)
	}
}

func (m *mobile) stopTrack() {
	if m.track == nil {
		return
	}
	m.pauseTrack()
	m.track.Player.Close()
	m.track = nil
	m.trackOpen.Set(false)
	if m.announced {
		mygo.NowPlaying.Clear()
		m.announced = false
	}
}

func peerDisplayName(p lan.PeerInfo) string {
	if n := strings.TrimSpace(p.Name); n != "" && !strings.EqualFold(n, "localhost") {
		return n
	}
	return "Speaker " + p.IP
}
