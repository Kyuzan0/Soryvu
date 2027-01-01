package main

import (
	"fmt"
	"log"
	"math"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	output "github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/internal/audio"
	"soryvu/internal/update"
)

type app struct {
	updates *update.Controller
	*network
	tray                   *mygo.Tray
	trayKey                string
	outputError            func() error
	song                   *audio.Song
	page, role, statusKind *ui.Signal[string]
	isPlaying              *ui.Signal[bool]
	title, status, clock   *ui.Signal[string]
	volume, progress       *ui.Signal[float64]
	playing                bool
	generation             int
}

func newApp() *app {
	return &app{
		updates:     update.New(),
		network:     networkUI(),
		outputError: output.Err,
		page:        ui.NewSignal("host"),
		role:        ui.NewSignal("local"),
		statusKind:  ui.NewSignal("info"),
		isPlaying:   ui.NewSignal(false),
		title:       ui.NewSignal("Pilih rekaman WAV"),
		status:      ui.NewSignal("PCM 16-bit · Mono atau stereo · Maks. 128 MiB"),
		clock:       ui.NewSignal("00:00 / 00:00"),
		volume:      ui.NewSignal(0.5),
		progress:    ui.NewSignal(-1.0),
	}
}

func (a *app) setPlaying(v bool) {
	a.playing = v
	a.isPlaying.Set(v)
}

func (a *app) setStatus(kind, msg string) {
	a.statusKind.Set(kind)
	a.status.Set(msg)
}

func (a *app) load(path, label string) {
	a.generation++
	g := a.generation
	a.setStatus("info", "Membaca audio…")
	go func() {
		song, e := audio.Open(path)
		mygo.RunOnMain(func() {
			if g != a.generation {
				if song != nil {
					song.Player.Close()
				}
				return
			}
			a.accept(song, label, e)
		})
	}()
}

func (a *app) accept(song *audio.Song, label string, e error) {
	if e != nil {
		a.setStatus("error", "WAV tidak dapat dibaca. Pilih PCM 16-bit hingga 128 MiB.")
		return
	}
	a.stop()
	if a.song != nil {
		a.song.Player.Close()
	}
	a.song = song
	a.setPlaying(false)
	song.Player.SetVolume(a.volume.Peek())
	if r := []rune(label); len(r) > 36 {
		label = string(r[:33]) + "…"
	}
	a.title.Set(label)
	a.progress.Set(-1)
	a.update()
	a.setStatus("success", fmt.Sprintf("Siap · %d Hz · %d kanal", song.Rate, song.Channels))
}

func (a *app) toggle() {
	if a.r != nil || a.end != nil {
		a.setStatus("warning", "Hentikan koneksi speaker atau audio sistem di menu LAN terlebih dahulu.")
		return
	}
	if a.song == nil {
		a.setStatus("warning", "Pilih WAV atau buka audio uji terlebih dahulu.")
		return
	}
	p := a.song.Player
	if a.playing {
		p.Pause()
		a.stopMirror()
		a.start = time.Time{}
		if a.h != nil {
			a.h.Idle()
		}
		a.setStatus("info", "Dijeda")
	} else if a.h != nil {
		if p.Position() >= p.Duration() {
			p.Stop()
		}
		a.schedule()
	} else {
		offset := p.Position()
		if offset >= p.Duration() {
			offset = 0
		}
		p.Play()
		a.setStatus("success", "Memutar")
		a.startMirror(offset)
	}
	a.setPlaying(!a.playing)
	if !a.playing {
		a.update()
	}
}

func (a *app) stop() {
	a.stopMirror()
	a.start = time.Time{}
	if a.h != nil && a.end == nil {
		a.h.Idle()
	}
	if a.song == nil {
		return
	}
	a.song.Player.Stop()
	a.setPlaying(false)
	a.setStatus("info", "Berhenti")
	a.update()
}

func stamp(t time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(t.Seconds())/60, int(t.Seconds())%60)
}

func (a *app) update() {
	if a.song == nil {
		return
	}
	p := a.song.Player
	pos, d := p.Position(), p.Duration()
	a.clock.Set(stamp(pos) + " / " + stamp(d))
	if d > 0 {
		a.progress.Set(float64(pos) / float64(d))
	}
	if !a.playing {
		return
	}
	if !a.start.IsZero() {
		if time.Now().Before(a.start) {
			return
		}
		if late := time.Since(a.start); late > 5*time.Millisecond {
			p.Seek(p.Position() + late)
		}
		a.start = time.Time{}
		offset := p.Position()
		if offset >= p.Duration() {
			offset = 0
		}
		p.Play()
		a.setStatus("success", "Memutar")
		a.startMirror(offset)
		return
	}
	if a.h != nil {
		a.h.Observe(time.Now(), pos)
	}
	if p.Err() != nil {
		a.stop()
		a.setStatus("error", "Gagal memutar. Pilih WAV lain.")
		return
	}
	if a.outputError() != nil {
		if a.h != nil {
			a.h.Idle()
		}
		p.Pause()
		a.stopMirror()
		a.setPlaying(false)
		a.setStatus("error", "Keluaran tidak tersedia. Periksa speaker Windows.")
		return
	}
	if !p.Playing() {
		if a.h != nil {
			a.h.Idle()
		}
		a.setPlaying(false)
		a.setStatus("info", "Selesai")
		a.progress.Set(1)
		return
	}
}

func (a *app) demo() {
	a.generation++
	song, e := audio.Calibration()
	a.accept(song, "Pulsa uji · 12 detik", e)
}

func (a *app) navItem(key string, icon *ui.SVG, label string, trailing func()) {
	ui.DynamicOn(func() bool { return a.page.Get() == key }, func(active bool) {
		bg := s.RGBA(0, 0, 0, 0)
		fg := colorTextMuted
		icFg := colorTextMuted
		weight := s.Medium
		if active {
			bg = colorAccentTint
			fg = colorText
			icFg = colorAccent
			weight = s.Semibold
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(36),
			s.PaddingX(8),
			s.Gap(10),
			s.Align(s.Center),
			s.Radius(6),
			s.Background(bg),
			s.Hover(s.Background(colorSecBg)),
		).OnClick(func() { a.page.Set(key) }).Children(func() {
			barColor := s.RGBA(0, 0, 0, 0)
			if active {
				barColor = colorAccent
			}
			ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(barColor), s.Shrink(0))
			ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(icFg), s.Shrink(0))
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(fg), s.Grow(1), s.Shrink(1))
			if trailing != nil {
				trailing()
			}
		})
	})
}

func (a *app) modeBadge() {
	ui.Row().Style(
		s.Gap(6),
		s.Align(s.Center),
		s.PaddingX(10),
		s.PaddingY(5),
		s.Radius(14),
		s.Background(colorAccentTint),
		s.BorderWidth(1),
		s.BorderColor(colorAccentLine),
	).Children(func() {
		ui.DynamicOn(func() string { return a.role.Get() }, func(role string) {
			ic := iconModeSpeaker
			if role != "local" {
				ic = iconModeLAN
			}
			ui.Icon(ic).Style(s.Width(13), s.Height(13), s.TextColor(colorAccent))
		})
		ui.Text(func() string { return a.mode.Get() }).Style(s.TextColor(colorAccent), s.FontSize(11), s.FontWeight(s.Semibold))
	})
}

func (a *app) titleBar() {
	ctx := ui.Current()
	tb := ctx.TitleBar().Get()
	rightPad := float32(16)
	if tb.Right > 0 {
		rightPad = tb.Right + 12
	}
	h := tb.Height
	if h < 38 {
		h = 38
	}
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Height(h),
		s.PaddingLeft(16),
		s.PaddingRight(rightPad),
		s.Align(s.Center),
		s.Gap(10),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorDivider),
	).Children(func() {
		ui.Icon(iconWave).Style(s.Width(16), s.Height(16), s.TextColor(colorAccent))
		ui.Text("Soryvu").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
		ui.Spacer()
		a.modeBadge()
	})
}

func (a *app) playerPage() {
	pageHeader(iconWave, "Pemutar", "Putar berkas WAV lokal atau kirim langsung ke seluruh speaker LAN.", func() {
		ui.DynamicOn(func() int {
			if !a.hosting.Get() {
				return -1
			}
			return a.peerCount.Get()
		}, func(n int) {
			text := "Lokal saja"
			if n >= 0 {
				text = fmt.Sprintf("Siar ke %d speaker", n)
			}
			ui.Badge(text)
		})
	})
	ui.Show(func() bool { return a.song != nil }, func() {
		infoBar(a.statusKind, a.status)
	})
	card(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Text(func() string { return a.title.Get() }).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text("PCM 16-bit · Mono / Stereo · Maks. 128 MiB").Style(s.FontSize(12), s.TextColor(colorTextMuted))
			})
			ui.Text(func() string { return a.clock.Get() }).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorAccent), s.FontFeatures("tnum"))
		})
		wave := ui.Box().Style(
			s.Width(s.Fill),
			s.Height(104),
			s.Padding(12),
			s.Radius(6),
			s.Background(colorCardSubtle),
			s.BorderWidth(1),
			s.BorderColor(colorDivider),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Draw(func(p *ui.Painter, b ui.Rect) {
			if a.song == nil {
				return
			}
			padX := float32(12)
			padY := float32(12)
			innerW := b.W - padX*2
			innerH := b.H - padY*2
			if innerW <= 0 || innerH <= 0 {
				return
			}
			step := innerW / 96
			for i := 0; i < 96; i++ {
				h := float32(3) + float32(math.Sqrt(float64(a.song.Peaks[i])))*(innerH-3)
				c := s.Hex("#3F5A66")
				if float64(i) < a.progress.Peek()*96 {
					c = colorAccent
				}
				p.Fill(ui.Rect{X: b.X + padX + float32(i)*step, Y: b.Y + padY + (innerH-h)/2, W: step * .62, H: h}, c, 2)
			}
		}).Children(func() {
			ui.Show(func() bool { return a.song == nil }, func() {
				ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text("Belum ada berkas WAV dimuat").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorTextMuted))
					ui.Text("Klik Pilih WAV atau coba Audio uji untuk memeriksa keluaran suara.").Style(s.FontSize(12), s.TextColor(colorTextCaption))
				})
			})
		})
		ui.Watch(func() float64 { return a.progress.Get() }, func(_, _ float64) { wave.Repaint() })
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Button("Putar / Jeda").Style(primaryBtnStyle(), s.MinWidth(138)).OnClick(a.toggle)
			ui.Button("Berhenti").Style(secondaryBtnStyle()).OnClick(a.stop)
			ui.Spacer()
			ui.Button("Pilih WAV").Style(secondaryBtnStyle()).OnClick(func() {
				paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Pilih WAV", Filters: []mygo.FileFilter{{Name: "WAV", Extensions: []string{"wav"}}}})
				if e != nil {
					a.setStatus("error", "Gagal membuka dialog pemilihan berkas.")
					return
				}
				if len(paths) > 0 {
					a.load(paths[0], filepath.Base(paths[0]))
				}
			})
			ui.Button("Audio uji").Style(secondaryBtnStyle()).OnClick(a.demo)
		})
	})
	card(func() {
		sectionLabel("KELUARAN UTAMA")
		sliderRow("Volume pemutar", a.volume, 0, 1, func() string { return fmt.Sprintf("%.0f%%", a.volume.Get()*100) })
	})
}

func (a *app) view() {
	ctx := ui.Current()
	ctx.SetTheme(soryvuTheme())
	ui.Watch(func() float64 { return a.volume.Get() }, func(v, _ float64) {
		if a.monitor != nil {
			a.monitor.Volume(int(v * 100))
		}
		if a.r != nil {
			a.r.Volume(int(v * 100))
		}
		if a.song != nil {
			a.song.Player.SetVolume(v)
		}
	})
	ui.Watch(func() float64 { return a.level.Get() }, func(v, _ float64) {
		if a.mirror != nil {
			a.mirror.Volume(int(v * 100))
		}
	})
	ui.Watch(func() float64 { return a.monitorDelay.Get() }, func(v, _ float64) {
		if a.monitor != nil {
			a.monitor.Delay(int(v))
		}
	})
	ui.Watch(func() float64 { return a.delay.Get() }, func(v, _ float64) {
		if a.r != nil {
			a.r.Delay(int(v))
		}
	})
	ui.Watch(func() int { return a.channel.Get() }, func(v, _ int) {
		if a.r != nil {
			a.r.Channel(v)
		}
	})

	rootBg := colorWinBg
	sidebarBg := colorSidebarSolid
	if ctx.Vibrancy().Get() {
		rootBg = s.RGBA(16, 22, 26, 0.35)
		sidebarBg = s.RGBA(18, 26, 31, 0.45)
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(rootBg), s.TextColor(colorText)).Children(func() {
		a.titleBar()
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Column().Style(
				s.Width(208),
				s.Height(s.Fill),
				s.Background(sidebarBg),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(colorDivider),
				s.Padding(10),
				s.Gap(4),
			).Children(func() {
				ui.Text("Utama").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorTextCaption), s.PaddingX(10), s.PaddingTop(4), s.PaddingBottom(2))
				a.navItem("host", iconRadio, "Host LAN", func() {
					ui.Show(a.hosting, func() {
						ui.Badge("ON")
					})
				})
				a.navItem("speakers", iconPair, "Speaker", func() {
					ui.Show(a.hosting, func() {
						ui.Badge(func() string { return fmt.Sprintf("%d", a.peerCount.Get()) })
					})
				})
				a.navItem("receiver", iconModeLAN, "Speaker LAN", func() {
					ui.Show(a.receiving, func() {
						ui.Badge("ON")
					})
				})
				ui.Text("Alat & Sistem").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorTextCaption), s.PaddingX(10), s.PaddingTop(10), s.PaddingBottom(2))
				a.navItem("player", iconWave, "Pemutar", func() {
					ui.Show(a.isPlaying, func() {
						ui.Badge("PLAY")
					})
				})
				a.navItem("settings", iconGear, "Pengaturan", nil)
			})
			ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(780), s.Gap(12)).Children(func() {
						ui.DynamicOn(func() string { return a.page.Get() }, func(p string) {
							switch p {
							case "player":
								a.playerPage()
							case "speakers":
								a.speakersPage()
							case "receiver":
								a.receiverPage()
							case "settings":
								a.settingsPage()
							default:
								a.hostPage()
							}
						})
					})
				})
			})
		})
	})
	a.updates.Dialogs()
	a.confirm.Dialogs()
}

func bringWindowToFront(w *mygo.Window) {
	if w == nil {
		return
	}
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	run(nil)
}

func run(ready func(*mygo.Window, *app)) {
	a := newApp()
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	done := make(chan struct{})
	defer close(done)
	var offSecond func()
	mygo.App.WhenReady(func() {
		a.updates.Start(func() bool { return a.playing || a.h != nil || a.r != nil || a.mirror != nil })
		window := mygo.NewWindow(mygo.WindowOptions{
			Title:           "Soryvu",
			Width:           920,
			Height:          680,
			MinWidth:        760,
			MinHeight:       540,
			TitleBarStyle:   mygo.TitleBarHidden,
			Vibrancy:        mygo.VibrancyMica,
			BackgroundColor: "#10161A",
			StateKey:        "main",
			Content:         ui.View(a.view),
		})
		offSecond = mygo.App.OnSecondInstance(func([]string, string) {
			mygo.RunOnMain(func() { bringWindowToFront(window) })
		})
		a.setupTray(window)
		if ready != nil {
			ready(window, a)
		}
		go func() {
			ticker := time.NewTicker(125 * time.Millisecond)
			defer ticker.Stop()
			ticks := 0
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					ticks++
					// Throttle while minimized to ~500 ms so capture errors,
					// disconnects, track completion, and tray state stay current.
					if window.IsMinimized() && ticks%4 != 0 {
						continue
					}
					mygo.RunOnMain(func() {
						a.tick()
						a.syncTray()
					})
				}
			}
		}()
	})
	defer a.updates.Stop()
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if offSecond != nil {
		offSecond()
	}
	if a.tray != nil {
		a.tray.Destroy()
	}
	a.stopMirror()
	a.disconnect()
	if a.song != nil {
		a.song.Player.Close()
	}
}
