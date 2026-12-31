package main

import (
	"fmt"
	"github.com/egoist/mygo"
	output "github.com/egoist/mygo/audio"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"log"
	"math"

	"path/filepath"
	"soryvu/assets"
	"soryvu/internal/audio"
	"soryvu/internal/update"
	"time"
)

var (
	iconModeLAN     = assets.Icon("lan")
	iconModeSpeaker = assets.Icon("speaker")
	iconWave        = assets.Icon("waveform")
	iconVolume      = assets.Icon("volume")
)

type app struct {
	updates *update.Controller
	*network
	tray                 *mygo.Tray
	trayKey              string
	outputError          func() error
	song                 *audio.Song
	title, status, clock *ui.Signal[string]
	volume, progress     *ui.Signal[float64]
	playing              bool
	generation           int
}

func newApp() *app {
	return &app{updates: update.New(), network: networkUI(), outputError: output.Err, title: ui.NewSignal("Pilih rekaman WAV"), status: ui.NewSignal("PCM 16-bit   /   Mono atau stereo   /   Maks. 128 MiB"), clock: ui.NewSignal("00:00   /   00:00"), volume: ui.NewSignal(0.5), progress: ui.NewSignal(-1.0)}
}
func (a *app) load(path, label string) {
	a.generation++
	g := a.generation
	a.status.Set("Membaca audio…")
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
		a.status.Set("WAV tidak dapat dibaca. Pilih PCM 16-bit hingga 128 MiB.")
		return
	}
	a.stop()
	if a.song != nil {
		a.song.Player.Close()
	}
	a.song = song
	a.playing = false
	song.Player.SetVolume(a.volume.Peek())
	if r := []rune(label); len(r) > 31 {
		label = string(r[:28]) + "…"
	}
	a.title.Set(label)
	a.progress.Set(-1)
	a.update()
	a.status.Set(fmt.Sprintf("Siap   /   %d Hz   /   %d kanal", song.Rate, song.Channels))
}
func (a *app) toggle() {
	if a.r != nil || a.end != nil {
		a.status.Set("Hentikan koneksi speaker atau audio sistem di menu LAN.")
		return
	}
	if a.song == nil {
		a.status.Set("Pilih WAV atau buka audio uji terlebih dahulu.")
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
		a.status.Set("Dijeda")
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
		a.status.Set("Memutar")
		a.startMirror(offset)
	}
	a.playing = !a.playing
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
	a.playing = false
	a.status.Set("Berhenti")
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
	a.clock.Set(stamp(pos) + "   /   " + stamp(d))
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
		a.status.Set("Memutar")
		a.startMirror(offset)
		return
	}
	if a.h != nil {
		a.h.Observe(time.Now(), pos)
	}
	if p.Err() != nil {
		a.stop()
		a.status.Set("Gagal memutar. Pilih WAV lain.")
		return
	}
	if a.outputError() != nil {
		if a.h != nil {
			a.h.Idle()
		}
		p.Pause()
		a.stopMirror()
		a.playing = false
		a.status.Set("Keluaran tidak tersedia. Periksa speaker Windows.")
		return
	}
	if !p.Playing() {
		if a.h != nil {
			a.h.Idle()
		}
		a.playing = false
		a.status.Set("Selesai")
		a.progress.Set(1)
		return
	}
}
func (a *app) demo() {
	a.generation++
	song, e := audio.Calibration()
	a.accept(song, "Pulsa uji · 12 detik", e)
}
func (a *app) view() {
	accent := s.Hex("#53D9B0")
	secondary := s.Of(s.Background(s.Hex("#2C414B")), s.BorderColor(s.Hex("#415963")), s.TextColor(s.Hex("#F5FFFC")), s.Radius(9), s.Height(40), s.Width(122), s.Hover(s.Background(s.Hex("#385765"))), s.Pressed(s.Background(s.Hex("#25404D"))))
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(30), s.Gap(18), s.Background(s.Hex("#10181E")), s.TextColor(s.Hex("#E7F5F2"))).Children(func() {
		ui.Row().Style(s.Gap(24), s.Align(s.Center)).Children(func() {
			ui.Button(a.updates.Label).Style(secondary, s.Width(222)).OnClick(a.updates.Check)
			ui.Button("Pemutar / LAN").Style(secondary).OnClick(func() { a.tab.Set(!a.tab.Peek()) })
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Icon(func() *ui.SVG {
					if a.h != nil || a.r != nil {
						return iconModeLAN
					}
					return iconModeSpeaker
				}).Style(s.Width(16), s.Height(16), s.TextColor(accent))
				ui.Text(func() string { return a.mode.Get() }).Style(s.TextColor(accent), s.FontSize(12))
			})
		})
		a.updates.Controls()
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
		ui.Show(a.tab, a.panel, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(22), s.Gap(14), s.Background(s.Hex("#1A2830")), s.Radius(18)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Icon(iconWave).Style(s.Width(20), s.Height(20), s.TextColor(accent))
					ui.Text(func() string { return a.title.Get() }).Style(s.FontSize(21), s.FontWeight(s.Bold))
				})
				ui.Text(func() string { return a.status.Get() }).Style(s.FontSize(13), s.TextColor(s.Hex("#ABBFCA")))
				wave := ui.Box().Style(s.Width(s.Fill), s.Height(92)).Draw(func(p *ui.Painter, b ui.Rect) {
					step := b.W / 96
					for i := 0; i < 96; i++ {
						h := float32(3)
						if a.song != nil {
							h += float32(math.Sqrt(float64(a.song.Peaks[i]))) * (b.H - 3)
						}
						color := s.Hex("#7195A1")
						if float64(i) < a.progress.Peek()*96 {
							color = accent
						}
						p.Fill(ui.Rect{X: b.X + float32(i)*step, Y: b.Y + (b.H-h)/2, W: step * .65, H: h}, color, 2)
					}
				})
				ui.Watch(func() float64 { return a.progress.Get() }, func(_, _ float64) { wave.Repaint() })
				ui.Text(func() string { return a.clock.Get() }).Style(s.TextColor(accent))
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Button("Putar / Jeda").Style(s.Background(accent), s.TextColor(s.Hex("#102C26")), s.Radius(9), s.Height(40), s.Width(154), s.Hover(s.Background(s.Hex("#73EAC7"))), s.Pressed(s.Background(s.Hex("#46C59F")))).OnClick(a.toggle)
					ui.Button("Berhenti").Style(secondary).OnClick(a.stop)
				})
			})
			ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconVolume).Style(s.Width(16), s.Height(16), s.TextColor(accent))
					ui.Text("Volume")
				})
				ui.Slider(a.volume, 0, 1).Style(s.Width(330))
				ui.Text(func() string { return fmt.Sprintf("%.0f%%", a.volume.Get()*100) })
			})
			ui.Row().Style(s.Gap(12)).Children(func() {
				ui.Button("Pilih WAV").Style(secondary).OnClick(func() {
					paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Pilih WAV", Filters: []mygo.FileFilter{{Name: "WAV", Extensions: []string{"wav"}}}})
					if e != nil {
						a.status.Set("Gagal membuka dialog")
						return
					}
					if len(paths) > 0 {
						a.load(paths[0], filepath.Base(paths[0]))
					}
				})
				ui.Button("Audio uji").Style(secondary).OnClick(a.demo)
			})
		})
	})
}
func main() { run(nil) }
func run(ready func(*mygo.Window)) {
	a := newApp()
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	mygo.App.WhenReady(func() {
		a.updates.Start(func() bool { return a.playing || a.h != nil || a.r != nil || a.mirror != nil })
		window := mygo.NewWindow(mygo.WindowOptions{Title: "Soryvu", Width: 730, Height: 710, MinWidth: 700, MinHeight: 690, Content: ui.View(a.view)})
		a.setupTray(window)
		if ready != nil {
			ready(window)
		}
		go func() {
			for range time.Tick(125 * time.Millisecond) {
				mygo.RunOnMain(func() {
					a.tick()
					a.syncTray()
				})
			}
		}()
	})
	defer a.updates.Stop()
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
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
