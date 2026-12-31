package main

import (
	"fmt"
	"github.com/egoist/mygo"
	"soryvu/internal/audio"
	"soryvu/internal/lan"
	"time"
)

func (m *mobile) openHost() {
	if m.receiver != nil || m.host != nil {
		return
	}
	ips := lan.Addresses()
	if len(ips) == 0 {
		m.status.Set("Tidak ada alamat LAN privat")
		return
	}
	h, e := lan.Listen(ips[0])
	if e != nil {
		m.status.Set("Host tidak dapat dimulai")
		return
	}
	m.clearSearch()
	m.host = h
	m.hosting.Set(true)
	m.status.Set("Pilih WAV setelah speaker terhubung")
	m.hostTick()
}
func (m *mobile) decide(allow bool) {
	if m.host != nil && m.pending.Code != "" {
		m.host.Decide(m.pending.Code, allow)
		m.hostTick()
	}
}
func (m *mobile) hostTick() {
	h := m.host
	m.visible.Set(h.Visible())
	p, n := h.Peers()
	m.pending = p
	m.hasPending.Set(p.Code != "")
	m.hostInfo.Set(fmt.Sprintf("%s\n#%s\n%d speaker | %s %s", h.URL, h.Pin, n, p.IP, p.Code))
	if m.track == nil || m.start.IsZero() || time.Now().Before(m.start) {
		return
	}
	if m.track.Player.Err() != nil {
		m.stopTrack()
		m.status.Set("Gagal memutar WAV. Pilih berkas lain.")
		return
	}
	if !m.track.Player.Playing() {
		m.stopTrack()
		m.status.Set("Pemutaran berakhir")
		return
	}
	h.Observe(time.Now(), m.track.Player.Position())
}
func (m *mobile) pickTrack() {
	paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Pilih WAV", Filters: []mygo.FileFilter{{Name: "WAV", Extensions: []string{"wav"}}}})
	if e != nil {
		m.status.Set("Pemilih WAV tidak tersedia")
		return
	}
	if len(paths) == 0 || m.host == nil {
		return
	}
	song, e := audio.Open(paths[0])
	if e != nil {
		m.status.Set("Gunakan WAV PCM 16-bit hingga 128 MiB")
		return
	}
	m.stopTrack()
	m.track = song
	song.Player.SetVolume(m.volume.Peek())
	m.resumeTrack()
}
func (m *mobile) resumeTrack() {
	if m.track == nil || !m.start.IsZero() {
		return
	}
	song := m.track
	at := time.Now().Add(lan.Lead)
	m.start = at
	m.host.File(song.PCM, int(song.Rate), int(song.Channels), at, song.Player.Position())
	m.status.Set("Menyiapkan WAV")
	time.AfterFunc(time.Until(at), func() {
		mygo.RunOnMain(func() {
			if m.start != at || m.track != song {
				return
			}
			song.Player.Play()
			m.status.Set("Menyiarkan WAV")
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
	m.track.Player.Pause()
	m.host.Idle()
	m.status.Set("WAV dijeda")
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
	if m.announced {
		mygo.NowPlaying.Clear()
		m.announced = false
	}
}
