package main

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/skip2/go-qrcode"
)

func (m *mobile) sourceTitle() string {
	switch {
	case m.capturing.Get():
		if m.livePaused.Get() {
			return "Siaran dijeda"
		}
		return "Siaran audio HP"
	case m.playing.Get():
		return "Menyiarkan WAV"
	case m.trackOpen.Get():
		return "WAV dijeda"
	case m.connected.Get():
		if m.paused.Get() {
			return "Audio dijeda"
		}
		return "Penerima LAN"
	case m.hosting.Get():
		return "Host siap"
	}
	return "Siarkan audio"
}
func (m *mobile) durationLabel() string {
	if m.connected.Get() {
		return fmt.Sprintf("Volume %.0f%%", 100*m.volume.Get())
	}
	return m.elapsed.Get()
}
func (m *mobile) tickVisuals() {
	if m.searching.Peek() || m.playing.Peek() || m.capturing.Peek() && !m.livePaused.Peek() || m.connected.Peek() && !m.paused.Peek() {
		m.phase.Set((m.phase.Peek() + 1) % 40)
	}
	var d time.Duration
	if m.capturing.Peek() {
		d = m.liveElapsed
		if !m.livePaused.Peek() {
			d += time.Since(m.liveSince)
		}
	} else if m.track != nil {
		d = m.track.Player.Position()
	} else {
		return
	}
	m.elapsed.Set(fmt.Sprintf("%02d:%02d", int(d.Minutes()), int(d.Seconds())%60))
}
func (m *mobile) visual(radar bool) {
	ui.Column().Style(s.Width(s.Fill), s.PaddingY(12), s.Gap(6), s.Radius(18), s.Background(mColorAccentTint), s.Align(s.Center)).Children(func() {
		if radar {
			ui.Text(func() string {
				if m.searching.Get() {
					return "Mencari host…"
				}
				return "Jadikan HP ini speaker"
			}).Style(s.FontSize(17), s.FontWeight(s.Semibold))
		} else {
			ui.Text(m.sourceTitle).Style(s.FontSize(18), s.FontWeight(s.Semibold))
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(108)).Draw(func(p *ui.Painter, r ui.Rect) {
			phase := float64(m.phase.Get()) * math.Pi / 20
			mid := r.Y + r.H/2
			if radar {
				x := r.X + r.W/2
				for radius := float32(16); radius <= 50; radius += 16 {
					p.Border(ui.Rect{X: x - radius, Y: mid - radius, W: 2 * radius, H: 2 * radius}, mColorAccentLine, 1, radius)
				}
				p.Fill(ui.Rect{X: x - 5, Y: mid - 5, W: 10, H: 10}, mColorAccent, 5)
				if m.searching.Get() {
					var ray ui.Path
					ray.MoveTo(x, mid).LineTo(x+48*float32(math.Cos(phase)), mid+48*float32(math.Sin(phase)))
					p.StrokePath(&ray, 2, secondaryAccent)
				}
				return
			}
			for j := 0; j < 12; j++ {
				var path ui.Path
				path.MoveTo(r.X, mid)
				for i := 0; i <= 64; i++ {
					t := float64(i) / 64
					y := mid + float32(37*math.Sin(t*math.Pi)*math.Sin(t*math.Pi*3+phase+float64(j)*.12))
					path.LineTo(r.X+float32(t)*r.W, y)
				}
				p.StrokePathGradient(&path, 1.5, ui.LinearGradient{From: mColorAccent, To: secondaryAccent, Angle: 90})
			}
		})
		ui.Show(func() bool { return m.capturing.Get() || m.trackOpen.Get() }, func() { ui.Text(m.durationLabel).Style(s.FontSize(20), s.TextColor(secondaryAccent)) })
	})
}

func (m *mobile) hostQR() {
	if m.host == nil {
		return
	}
	code, err := qrcode.New(m.host.URL+"#"+m.host.Pin, qrcode.Medium)
	if err != nil {
		ui.Text("Kode QR tidak tersedia. Salin tautan host.")
		return
	}
	bits := code.Bitmap()
	ui.Box().Style(s.Width(s.Fill), s.Height(244)).Draw(func(p *ui.Painter, r ui.Rect) {
		n := float32(len(bits))
		size := float32(math.Floor(float64(min(r.W, r.H) / n)))
		if size < 1 {
			return
		}
		x, y := r.X+(r.W-size*n)/2, r.Y+(r.H-size*n)/2
		p.Fill(ui.Rect{X: x, Y: y, W: size * n, H: size * n}, s.Hex("#FFFFFF"), 0)
		for i, row := range bits {
			for j, on := range row {
				if on {
					p.Fill(ui.Rect{X: x + size*float32(j), Y: y + size*float32(i), W: size, H: size}, s.Hex("#000000"), 0)
				}
			}
		}
	})
	ui.Text("Pindai dengan kamera perangkat lain di Wi-Fi yang sama.").Style(s.FontSize(13))
}
