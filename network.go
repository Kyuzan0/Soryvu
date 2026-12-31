package main

import (
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"os/exec"
	"soryvu/internal/audio"
	"soryvu/internal/lan"
	"time"
)

type network struct {
	visible                                 *ui.Signal[bool]
	monitor                                 *lan.Receiver
	liveOn                                  *ui.Signal[bool]
	extra                                   *audio.Output
	mirror                                  *audio.Mirror
	device                                  *ui.Signal[string]
	level                                   *ui.Signal[float64]
	h                                       *lan.Host
	r                                       *lan.Receiver
	end                                     func()
	done                                    <-chan error
	pending                                 lan.Peer
	addr, link, line, request, remote, mode *ui.Signal[string]
	tab                                     *ui.Signal[bool]
	channel                                 *ui.Signal[int]
	delay                                   *ui.Signal[float64]
	start                                   time.Time
}

func networkUI() *network {
	addr := ""
	if ips := lan.Addresses(); len(ips) > 0 {
		addr = ips[0]
	}
	str := func(v string) *ui.Signal[string] { return ui.NewSignal(v) }
	return &network{visible: ui.NewSignal(false), channel: ui.NewSignal(0), liveOn: ui.NewSignal(false), device: str("Nonaktif"), level: ui.NewSignal(0.4), tab: ui.NewSignal(false), addr: str(addr), link: str("Host nonaktif"), line: str("Gunakan alamat lengkap dengan sidik jari TLS."), request: str("Belum ada permintaan"), remote: str(""), mode: str("AUDIO LOKAL"), delay: ui.NewSignal(0.0)}
}
func (a *app) endLive() {
	if a.end != nil {
		a.end()
		a.liveOn.Set(false)
		a.monitor = nil
		a.end = nil
		a.done = nil
	}
}
func (a *app) disconnect() {
	a.endLive()
	if a.h != nil {
		if !a.start.IsZero() {
			a.stop()
		}
		a.h.Close()
		a.h = nil
	}
	if a.r != nil {
		a.r.Close()
		a.r = nil
	}
	a.mode.Set("AUDIO LOKAL")
	a.visible.Set(false)
	a.link.Set("Host nonaktif")
	a.request.Set("Belum ada permintaan")
	a.pending = lan.Peer{}
	a.line.Set("Koneksi ditutup")
}
func (a *app) startHost() {
	if a.h != nil || a.r != nil {
		a.line.Set("Putuskan koneksi lama terlebih dahulu.")
		return
	}
	h, e := lan.Listen(a.addr.Peek())
	if e != nil {
		a.line.Set("Gagal membuka host. Periksa IP dan port 4318.")
		return
	}
	a.h = h
	a.link.Set(h.URL + "#" + h.Pin)
	a.line.Set("Buka tautan di ponsel. Cocokkan kode sebelum menerima.")
	if a.addr.Peek() == "127.0.0.1" {
		a.line.Set("USB via adb reverse tcp:4318 tcp:4318")
	}
	if a.playing {
		a.h.File(a.song.PCM, int(a.song.Rate), int(a.song.Channels), time.Now(), a.song.Player.Position())
	}
}
func (a *app) connect() {
	if a.h != nil || a.r != nil {
		a.line.Set("Putuskan koneksi lama terlebih dahulu.")
		return
	}
	r, e := lan.Join(a.remote.Peek())
	if e != nil {
		a.line.Set(e.Error())
		return
	}
	a.stop()
	a.r = r
	r.Volume(int(a.volume.Peek() * 100))
	r.Delay(int(a.delay.Peek()))
	r.Channel(a.channel.Peek())
	a.line.Set("Menghubungkan…")
	a.mode.Set("SPEAKER LAN")
}
func (a *app) live() { a.broadcast(false) }
func (a *app) broadcast(syncPC bool) {
	if a.h == nil {
		a.line.Set("Mulai host terlebih dahulu.")
		return
	}
	if a.end != nil {
		a.endLive()
		a.line.Set("Audio sistem dihentikan")
		return
	}
	_, count := a.h.Peers()
	if count == 0 {
		a.line.Set("Izinkan satu speaker terlebih dahulu.")
		return
	}
	a.stop()
	var local *lan.Receiver
	if syncPC {
		local = &lan.Receiver{}
		local.Volume(int(a.volume.Peek() * 100))
	}
	end, done, e := a.h.StartCapture(local)
	if e != nil {
		if syncPC {
			a.line.Set("Periksa CABLE Input dan speaker default Windows.")
		} else {
			a.line.Set("Loopback tidak tersedia. Periksa speaker Windows.")
		}
		return
	}
	a.monitor = local
	a.liveOn.Set(true)
	a.end = end
	a.done = done
	if syncPC {
		a.line.Set("Sinkron aktif · Arahkan aplikasi sumber ke CABLE Input.")
	} else {
		a.line.Set("Menyiarkan keluaran Windows · Mode cepat")
	}
}
func (a *app) tick() {
	if a.mirror != nil {
		select {
		case e := <-a.mirror.Result():
			a.mirror = nil
			if e != nil {
				a.status.Set("Keluaran tambahan terputus")
			}
		default:
		}
	}
	if a.r != nil {
		a.line.Set(a.r.Status())
		if a.r.Ended() {
			a.r = nil
			a.mode.Set("AUDIO LOKAL")
		}
	}
	if a.h != nil {
		a.visible.Set(a.h.Visible())
		pending, n := a.h.Peers()
		a.pending = pending
		if pending.Code != "" {
			a.request.Set(pending.IP + "  ·  " + pending.Code)
		} else {
			a.request.Set("Belum ada permintaan")
		}
		mode := "HOST"
		if pending.Code != "" {
			mode = "PERMINTAAN LAN"
		}
		if a.end != nil {
			mode = "AUDIO SISTEM"
			if a.monitor != nil {
				mode = "SINKRON"
				if a.h.HasSignal() {
					a.line.Set("Sinyal masuk · PC dan HP memakai jadwal yang sama.")
				} else {
					a.line.Set("Mixer Windows → aplikasi sumber → CABLE Input")
				}
			}
			select {
			case <-a.done:
				a.endLive()
				a.line.Set("Audio sistem terhenti")
			default:
			}
			if n == 0 && a.monitor == nil {
				a.endLive()
				a.line.Set("Siaran berhenti karena semua speaker putus.")
			}
		}
		a.mode.Set(fmt.Sprintf("%s   /   %d SPEAKER", mode, n))
	}
	if a.playing {
		a.update()
	}
}
func (a *app) schedule() {
	p := a.song.Player
	a.start = time.Now().Add(lan.Lead)
	a.h.File(a.song.PCM, int(a.song.Rate), int(a.song.Channels), a.start, p.Position())
	a.status.Set("Menyiapkan speaker…")
	scheduled := a.start
	time.AfterFunc(time.Until(scheduled), func() {
		mygo.RunOnMain(func() {
			if a.start == scheduled && a.playing {
				a.update()
			}
		})
	})
}
func (a *app) panel() {
	accent := s.Hex("#53D9B0")
	normal := s.Of(s.Background(s.Hex("#2C414B")), s.TextColor(s.Hex("#F5FFFC")), s.Radius(8), s.Height(35), s.Hover(s.Background(s.Hex("#385765"))), s.Pressed(s.Background(s.Hex("#25404D"))))
	label := func(v *ui.Signal[string]) {
		ui.Text(func() string { return v.Get() }).Style(s.TextColor(accent), s.FontSize(13))
	}
	row := func(f func()) { ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(f) }
	button := func(name string, fn func()) { ui.Button(name).Style(normal).OnClick(fn) }
	ui.Column().Style(s.Width(s.Fill), s.Padding(16), s.Gap(9), s.Background(s.Hex("#1A2830")), s.Radius(14)).Children(func() {
		label(a.link)
		row(func() {
			button("Ganti IP", func() {
				if a.h != nil {
					return
				}
				ips := append(lan.Addresses(), "127.0.0.1")
				if len(ips) == 0 {
					a.line.Set("Tidak ada IP LAN privat")
					return
				}
				idx := 0
				for i, v := range ips {
					if v == a.addr.Peek() {
						idx = (i + 1) % len(ips)
					}
				}
				a.addr.Set(ips[idx])
			})
			label(a.addr)
			button("Mulai host", a.startHost)
			button("Putuskan", a.disconnect)
		})
		row(func() {
			label(a.request)
			button("Izinkan", func() {
				if a.h != nil {
					a.h.Decide(a.pending.Code, true)
					a.tick()
				}
			})
			button("Tolak", func() {
				if a.h != nil {
					a.h.Decide(a.pending.Code, false)
					a.tick()
				}
			})
		})
		row(func() {
			ui.Show(func() bool { return a.liveOn.Get() }, func() { button("Hentikan siaran", a.live) }, func() { button("Siarkan sistem", a.live); button("Sinkron PC + HP", func() { a.broadcast(true) }) })
			button("Mixer Windows", func() {
				if e := exec.Command("explorer.exe", "ms-settings:apps-volume").Start(); e != nil {
					a.line.Set("Buka pengaturan suara Windows")
				}
			})
		})
		row(func() {
			button("Speaker WAV +", a.cycleOutput)
			label(a.device)
			ui.Slider(a.level, 0, 1).Style(s.Width(100))
		})
		row(func() {
			ui.Show(a.visible, func() {
				button("Sembunyikan", func() {
					if a.h != nil {
						a.h.Hide()
						a.visible.Set(false)
					}
				})
			}, func() {
				button("Tampilkan 60 dtk", func() {
					if a.h == nil {
						a.line.Set("Tekan Mulai host dahulu")
						return
					}
					if e := a.h.Show(); e != nil {
						a.line.Set("Discovery gagal. Periksa IP LAN dan UDP.")
						return
					}
					a.visible.Set(true)
					a.line.Set("Di HP, tekan Cari host dan cocokkan sidik jari.")
				})
			})
			button("Cari host DNS", func() {
				old := a.remote.Peek()
				a.line.Set("Mencari host LAN...")
				go func() {
					ip := lan.Discover()
					mygo.RunOnMain(func() {
						if a.r != nil || a.h != nil || old != a.remote.Peek() {
							return
						}
						if ip == "" {
							a.line.Set("Tidak ditemukan. Masukkan alamat lengkap.")
							return
						}
						a.remote.Set(ip + "#")
						a.line.Set("Tambahkan sidik jari TLS dari host")
					})
				}()
			})
		})
		row(func() {
			ui.TextInput(a.remote).Label("IP host").Placeholder("IP#sidik-jari").Style(s.Width(235), s.TextColor(s.Hex("#102C26")), s.Background(s.Hex("#EEF6F7")))
			button("Gabung", a.connect)
			button("Kanal", func() {
				v := (a.channel.Peek() + 1) % 4
				a.channel.Set(v)
				if a.r != nil {
					a.r.Channel(v)
				}
			})
			ui.Text(func() string { return lan.Channels[a.channel.Get()] })
		})
		row(func() {
			ui.Text("Otomatis + trim")
			ui.Slider(a.delay, -10, 350).Style(s.Width(185))
			ui.Text(func() string { return fmt.Sprintf("%+d ms", int(a.delay.Get())) })
		})
		row(func() {
			ui.Text("Volume")
			ui.Slider(a.volume, 0, 1).Style(s.Width(230))
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", a.volume.Get()*100) })
		})
		label(a.line)
		ui.Text("LAN tepercaya saja · TLS 1.3").Style(s.FontSize(12))
	})
	ui.Watch(func() float64 { return a.level.Get() }, func(v, _ float64) {
		if a.mirror != nil {
			a.mirror.Volume(int(v * 100))
		}
	})
	ui.Watch(func() float64 { return a.delay.Get() }, func(v, _ float64) {
		if a.r != nil {
			a.r.Delay(int(v))
		}
	})
}

func (a *app) cycleOutput() {
	devices := audio.Outputs()
	idx := 0
	if a.extra != nil {
		for i, d := range devices {
			if *a.extra == d {
				idx = i + 1
				break
			}
		}
	}
	a.stopMirror()
	a.extra = nil
	a.device.Set("Nonaktif")
	if len(devices) == 0 {
		a.line.Set("Tidak ada speaker Windows")
		return
	}
	if idx >= len(devices) {
		return
	}
	a.extra = &devices[idx]
	label := []rune(a.extra.Name)
	if len(label) > 22 {
		label = append(label[:21], '.')
	}
	a.device.Set(fmt.Sprintf("%d - %s", idx+1, string(label)))
	if a.playing && a.start.IsZero() {
		a.startMirror(a.song.Player.Position())
	}
}
func (a *app) stopMirror() {
	if a.mirror != nil {
		a.mirror.Stop()
		a.mirror = nil
	}
}
func (a *app) startMirror(offset time.Duration) {
	a.stopMirror()
	if a.extra == nil {
		return
	}
	m, e := a.song.MirrorTo(*a.extra, offset, int(a.level.Peek()*100))
	if e != nil {
		a.status.Set("Keluaran tambahan gagal. Periksa menu LAN.")
		a.line.Set(e.Error())
		return
	}
	a.mirror = m
}
