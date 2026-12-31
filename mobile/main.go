package main

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/backgroundaudio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/audio"
	"soryvu/internal/lan"
	"soryvu/internal/update"
)

type mobile struct {
	updates                            *update.Controller
	visible, searching                 *ui.Signal[bool]
	results                            *ui.Signal[*[]lan.Candidate]
	searchID                           int
	host                               *lan.Host
	hosting                            *ui.Signal[bool]
	pending                            lan.Peer
	track                              *audio.Song
	start                              time.Time
	hostInfo                           *ui.Signal[string]
	channel                            *ui.Signal[int]
	receiver                           *lan.Receiver
	address, status                    *ui.Signal[string]
	connected, paused                  *ui.Signal[bool]
	volume, trim                       *ui.Signal[float64]
	userPaused, interrupted, announced bool
	published                          mygo.PlaybackState
}

func newMobile() *mobile {
	return &mobile{updates: update.New(), visible: ui.NewSignal(false), searching: ui.NewSignal(false), results: ui.NewSignal(new([]lan.Candidate)), hosting: ui.NewSignal(false), hostInfo: ui.NewSignal(""), channel: ui.NewSignal(0),
		address: ui.NewSignal(""), status: ui.NewSignal("Di host, tekan Tampilkan 60 dtk. Lalu pilih Cari host."),
		connected: ui.NewSignal(false), paused: ui.NewSignal(false),
		volume: ui.NewSignal(.5), trim: ui.NewSignal(0.0),
	}
}
func (m *mobile) join() {
	if m.receiver != nil {
		return
	}
	r, err := lan.Join(m.address.Peek())
	if err != nil {
		m.status.Set(err.Error())
		return
	}
	m.clearSearch()
	m.receiver = r
	r.Volume(int(m.volume.Peek() * 100))
	r.Delay(int(m.trim.Peek()))
	r.Channel(m.channel.Peek())
	m.connected.Set(true)
	m.status.Set(r.Status())
}
func (m *mobile) stop() {
	m.clearSearch()
	m.visible.Set(false)
	if m.host != nil {
		m.stopTrack()
		m.host.Close()
		m.host = nil
		m.hosting.Set(false)
		m.hostInfo.Set("")
		m.pending = lan.Peer{}
	}
	if m.receiver != nil {
		m.receiver.SetPaused(true)
		m.receiver.Close()
		m.receiver = nil
	}
	m.connected.Set(false)
	m.userPaused, m.interrupted = false, false
	m.paused.Set(false)
	if m.announced {
		mygo.NowPlaying.Clear()
		m.announced = false
	}
}
func (m *mobile) command(cmd mygo.MediaCommand) {
	if m.host != nil {
		if cmd == mygo.MediaStop {
			m.stop()
		} else if cmd == mygo.MediaPause {
			m.pauseTrack()
		} else if cmd == mygo.MediaPlay {
			m.resumeTrack()
		}
		return
	}
	if m.receiver == nil {
		return
	}
	switch cmd {
	case mygo.MediaPause:
		m.userPaused = true
	case mygo.MediaPlay:
		m.userPaused = false
		m.interrupted = false
	case mygo.MediaStop:
		m.stop()
		m.status.Set("Sesi ditutup.")
		return
	default:
		return
	}
	m.refresh()
}
func (m *mobile) event(e backgroundaudio.Event) {
	if m.host != nil {
		switch e.Kind {
		case backgroundaudio.FocusLost, backgroundaudio.OutputRemoved, backgroundaudio.FocusLostTransient, backgroundaudio.Interrupted, backgroundaudio.Duck:
			m.pauseTrack()
		}
		return
	}
	if m.receiver == nil {
		return
	}
	switch e.Kind {
	case backgroundaudio.FocusLost, backgroundaudio.OutputRemoved:
		m.userPaused = true
	case backgroundaudio.FocusLostTransient, backgroundaudio.Interrupted, backgroundaudio.Duck:
		m.interrupted = true
	case backgroundaudio.FocusGained:
		m.interrupted = false
	case backgroundaudio.InterruptionEnded:
		m.interrupted = false
		if !e.ResumeAllowed {
			m.userPaused = true
		}
	default:
		return
	}
	m.refresh()
}
func (m *mobile) refresh() {
	if m.host != nil {
		m.hostTick()
		return
	}
	r := m.receiver
	if r == nil {
		return
	}
	if r.Ended() {
		m.status.Set(r.Status())
		m.stop()
		return
	}
	pause := m.userPaused || m.interrupted
	m.paused.Set(pause)
	r.SetPaused(pause)
	m.status.Set(r.Status())
	state := mediaState(r.State(), pause)
	if !m.announced && r.State() == lan.Receiving {
		m.announced = true
		m.published = state
		mygo.NowPlaying.Set(mygo.NowPlayingInfo{Title: "Soryvu", Artist: "Speaker LAN", State: state})
	} else if m.announced && state != m.published {
		m.published = state
		mygo.NowPlaying.SetPlayback(state, 0)
	}
}

func mediaState(s lan.State, pause bool) mygo.PlaybackState {
	if pause || s != lan.Receiving {
		return mygo.PlaybackPaused
	}
	return mygo.PlaybackPlaying
}
func (m *mobile) view() {
	ink := s.Hex("#ECF7F4")
	mint := s.Hex("#53D9B0")
	button := s.Of(s.Height(44), s.Radius(10), s.Background(mint), s.TextColor(s.Hex("#102C26")), s.Hover(s.Background(s.Hex("#73EAC7"))))
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#10181E"))).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16), s.TextColor(ink)).Children(func() {
			ui.Text("Soryvu").Style(s.FontSize(32), s.FontWeight(s.Bold))
			ui.Text("Speaker LAN").Style(s.TextColor(mint))
			ui.Button(m.updates.Label).Style(button).OnClick(m.updates.Check)
			m.updates.Controls()
			ui.Column().Style(s.Padding(16), s.Gap(12), s.Background(s.Hex("#1A2830")), s.Radius(14)).Children(func() {
				ui.Show(m.hosting, func() {
					ui.Text(func() string { return m.hostInfo.Get() })
					ui.Show(m.visible, func() { ui.Button("Sembunyikan").Style(button).OnClick(func() { m.host.Hide(); m.visible.Set(false) }) }, func() {
						ui.Button("Tampilkan 60 dtk").Style(button).OnClick(func() {
							if e := m.host.Show(); e != nil {
								m.status.Set("Discovery gagal. Gunakan alamat manual.")
								return
							}
							m.visible.Set(true)
						})
					})
					ui.Button("Izinkan").Style(button).OnClick(func() { m.decide(true) })
					ui.Button("Tolak").Style(button).OnClick(func() { m.decide(false) })
					ui.Button("Pilih WAV").Style(button).OnClick(m.pickTrack)
					ui.Button("Jeda / lanjut").Style(button).OnClick(func() {
						if m.start.IsZero() {
							m.resumeTrack()
						} else {
							m.pauseTrack()
						}
					})
					ui.Button("Tutup host").Style(button).OnClick(func() { m.stop(); m.status.Set("Host ditutup") })
				}, func() {
					ui.Show(func() bool { return !m.connected.Get() }, func() {
						ui.Show(m.searching, func() { ui.Text("Mencari selama 3 detik...") }, func() {
							ui.Button("Cari host").Style(button).OnClick(m.search)
						})
						ui.Dynamic(func() {
							list := *m.results.Get()
							if len(list) > 0 {
								ui.Text("Cocokkan sidik jari di layar host sebelum bergabung.")
							}
							for _, item := range list {
								ui.Text(item.IP)
								ui.Text(item.Pin).Style(s.FontSize(14))
								ui.Button("Cocok, gabung " + item.IP).Style(button).OnClick(func() {
									m.address.Set(item.IP + "#" + item.Pin)
									m.join()
								})
							}
						})
						ui.Text("Atau masukkan alamat manual")
						ui.TextInput(m.address).Label("Alamat host").Placeholder("IP#sidik-jari").Style(s.Width(s.Fill), s.TextColor(s.Hex("#102C26")), s.Background(ink))
						ui.Button("Gabung").Style(button).OnClick(m.join)
						ui.Button("Host WAV").Style(button).OnClick(m.openHost)
					}, func() {
						ui.Show(m.paused, func() { ui.Button("Lanjut").Style(button).OnClick(func() { m.command(mygo.MediaPlay) }) }, func() {
							ui.Button("Jeda HP").Style(button).OnClick(func() { m.command(mygo.MediaPause) })
						})
						ui.Button("Putuskan").Style(button).OnClick(func() { m.command(mygo.MediaStop) })
					})
				})
				ui.Text(func() string { return m.status.Get() }).Style(s.TextColor(ink))
			})
			ui.Text(func() string { return fmt.Sprintf("Volume HP · %.0f%%", m.volume.Get()*100) })
			ui.Slider(m.volume, 0, 1).Style(s.Width(s.Fill))
			ui.Text(func() string { return fmt.Sprintf("Koreksi tambahan · %+.0f ms", m.trim.Get()) })
			ui.Slider(m.trim, -10, 350).Style(s.Width(s.Fill))
			ui.Button("Ganti kanal").Style(button).OnClick(func() {
				v := (m.channel.Peek() + 1) % 4
				m.channel.Set(v)
				if m.receiver != nil {
					m.receiver.Channel(v)
				}
			})
			ui.Text(func() string { return lan.Channels[m.channel.Get()] })
			ui.Text("TLS 1.3 | Trim -10 hingga +350 ms").Style(s.FontSize(12))
		})
	})
	ui.Watch(func() float64 { return m.volume.Get() }, func(v, _ float64) {
		if m.receiver != nil {
			m.receiver.Volume(int(v * 100))
		} else if m.track != nil {
			m.track.Player.SetVolume(v)
		}
	})
	ui.Watch(func() float64 { return m.trim.Get() }, func(v, _ float64) {
		if m.receiver != nil {
			m.receiver.Delay(int(v))
		}
	})
}

func main() {
	m := newMobile()
	defer m.stop()
	defer mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, _ time.Duration) { m.command(cmd) })()
	defer backgroundaudio.OnEvent(m.event)()
	done := make(chan struct{})
	defer close(done)
	mygo.App.WhenReady(func() {
		m.updates.Start(func() bool { return m.host != nil || m.receiver != nil })
		mygo.NewWindow(mygo.WindowOptions{Title: "Soryvu", Width: 400, Height: 700, Content: ui.View(m.view)})
		go func() {
			tick := time.NewTicker(150 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-done:
					return
				case <-tick.C:
					mygo.RunOnMain(m.refresh)
				}
			}
		}()
	})
	defer m.updates.Stop()
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
