package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/assets"
)

var (
	uColorCard      = s.Hex("#192329")
	uColorBorder    = s.Hex("#2A3A43")
	uColorSubtle    = s.Hex("#131C21")
	uColorDivider   = s.Hex("#26353D")
	uColorAccent    = s.Hex("#53D9B0")
	uColorAccentHov = s.Hex("#6FE5C2")
	uColorAccentPrs = s.Hex("#42C49D")
	uColorAccentTxt = s.Hex("#0B241E")
	uColorAccentTnt = s.RGBA(83, 217, 176, 0.12)
	uColorAccentLn  = s.RGBA(83, 217, 176, 0.42)
	uColorText      = s.Hex("#EDF5F4")
	uColorMuted     = s.Hex("#9EB3BC")
	uColorSecBg     = s.Hex("#23313A")
	uColorSecHov    = s.Hex("#2C3E49")
	uColorSecPrs    = s.Hex("#1C2830")
	uColorSecBd     = s.Hex("#3A4F5A")
	uColorWarnBg    = s.RGBA(245, 185, 66, 0.12)
	uColorWarnBd    = s.RGBA(245, 185, 66, 0.42)
	uColorWarnTxt   = s.Hex("#F7CE76")
	uColorErrBg     = s.Hex("#3B1E24")
	uColorErrBd     = s.Hex("#7D3A46")
	uColorErrTxt    = s.Hex("#FFB8C1")
	uColorInfoBg    = s.RGBA(96, 195, 252, 0.11)
	uColorInfoBd    = s.RGBA(96, 195, 252, 0.36)
	uColorInfoTxt   = s.Hex("#8ED7FF")

	uIconDownload = assets.Icon("download")
	uIconShield   = assets.Icon("shield")
	uIconInfo     = assets.Icon("info")
	uIconCheck    = assets.Icon("check")
	uIconWarning  = assets.Icon("warning")
	uIconCross    = assets.Icon("cross")
)

type preferences struct {
	Disabled bool
	Skip     string
	Later    time.Time
	Deferred string
}

func (p preferences) allow(v string, now time.Time) bool {
	return !p.Disabled && p.Skip != v && (p.Deferred != v || !now.Before(p.Later))
}

type Controller struct {
	prefs          preferences
	file           string
	label          *ui.Signal[string]
	note, noteKind *ui.Signal[string]
	progress       *ui.Signal[float64]
	auto           *ui.Signal[bool]
	promptOpen     *ui.Signal[bool]
	installOpen    *ui.Signal[bool]
	modalVer       *ui.Signal[string]
	modalSize      *ui.Signal[string]
	modalNotes     *ui.Signal[string]
	checking       bool
	cancel         context.CancelFunc
	current        offer
	ready          string
	active         func() bool
	done           chan struct{}
}

func New() *Controller {
	return &Controller{
		label:       ui.NewSignal("Cek pembaruan"),
		note:        ui.NewSignal(""),
		noteKind:    ui.NewSignal("info"),
		progress:    ui.NewSignal(-1.0),
		auto:        ui.NewSignal(true),
		promptOpen:  ui.NewSignal(false),
		installOpen: ui.NewSignal(false),
		modalVer:    ui.NewSignal(""),
		modalSize:   ui.NewSignal(""),
		modalNotes:  ui.NewSignal(""),
		done:        make(chan struct{}),
	}
}

func cleanNotes(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "## ") {
			continue
		}
		if strings.HasPrefix(line, "### ") {
			line = strings.TrimPrefix(line, "### ")
		} else if strings.HasPrefix(line, "- ") {
			line = "• " + strings.TrimPrefix(line, "- ")
		}
		line = strings.ReplaceAll(line, "**", "")
		line = strings.ReplaceAll(line, "`", "")
		out = append(out, line)
	}
	res := strings.Join(out, "\n")
	if r := []rune(res); len(r) > 900 {
		res = string(r[:897]) + "…"
	}
	if res == "" {
		return "Pembaruan stabil dengan perbaikan dan peningkatan performa."
	}
	return res
}

func (u *Controller) setNote(kind, msg string) {
	u.noteKind.Set(kind)
	u.note.Set(msg)
}

func (u *Controller) Start(active func() bool) {
	u.active = active
	if dir, e := mygo.App.Path(mygo.PathUserData); e == nil {
		u.file = filepath.Join(dir, "updates.json")
		if data, e := os.ReadFile(u.file); e == nil {
			json.Unmarshal(data, &u.prefs)
		}
	}
	u.auto.Set(!u.prefs.Disabled)
	if cacheDir, e := mygo.App.Path(mygo.PathCache); e == nil {
		go cleanupStaleUpdates(cacheDir, Version, time.Now(), false)
	}
	go func() {
		timer := time.NewTimer(15 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-u.done:
				return
			case <-timer.C:
				mygo.RunOnMain(func() { u.check(false) })
				timer.Reset(6 * time.Hour)
			}
		}
	}()
}

func (u *Controller) Stop() {
	close(u.done)
	if u.cancel != nil {
		u.cancel()
	}
}

func (u *Controller) save() {
	if u.file == "" {
		u.label.Set("Setelan gagal disimpan")
		return
	}
	if os.MkdirAll(filepath.Dir(u.file), 0o700) != nil {
		u.label.Set("Setelan gagal disimpan")
		return
	}
	data, _ := json.Marshal(u.prefs)
	if os.WriteFile(u.file, data, 0600) != nil {
		u.label.Set("Setelan gagal disimpan")
	}
}

func (u *Controller) Controls() {
	ui.Switch(u.auto, "Cek update otomatis")
	ui.Watch(func() bool { return u.auto.Get() }, func(v, _ bool) {
		if v == !u.prefs.Disabled {
			return
		}
		u.prefs.Disabled = !v
		u.save()
	})
	ui.Show(func() bool { return u.progress.Get() >= 0 }, func() {
		ui.ProgressBar(u.progress).Style(s.Width(s.Fill))
	})
	ui.Show(func() bool { return u.note.Get() != "" }, func() {
		ui.DynamicOn(func() string { return u.noteKind.Get() }, func(kind string) {
			bg, bd, fg, ic := uColorInfoBg, uColorInfoBd, uColorInfoTxt, uIconInfo
			switch kind {
			case "success":
				bg, bd, fg, ic = uColorAccentTnt, uColorAccentLn, uColorAccent, uIconCheck
			case "warning":
				bg, bd, fg, ic = uColorWarnBg, uColorWarnBd, uColorWarnTxt, uIconWarning
			case "error":
				bg, bd, fg, ic = uColorErrBg, uColorErrBd, uColorErrTxt, uIconCross
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.PaddingX(12),
				s.PaddingY(9),
				s.Gap(10),
				s.Align(s.Center),
				s.Radius(8),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(bd),
			).Children(func() {
				ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.Shrink(0))
				ui.Text(func() string { return u.note.Get() }).Style(s.FontSize(12), s.TextColor(uColorText), s.Grow(1), s.Shrink(1))
			})
		})
	})
}

func uPrimaryBtn() s.Attr {
	return s.Of(
		s.Height(36),
		s.PaddingX(16),
		s.Radius(6),
		s.Background(uColorAccent),
		s.TextColor(uColorAccentTxt),
		s.FontSize(13),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(uColorAccentHov)),
		s.Pressed(s.Background(uColorAccentPrs)),
	)
}

func uSecondaryBtn() s.Attr {
	return s.Of(
		s.Height(36),
		s.PaddingX(14),
		s.Radius(6),
		s.Background(uColorSecBg),
		s.TextColor(uColorText),
		s.BorderWidth(1),
		s.BorderColor(uColorSecBd),
		s.FontSize(13),
		s.Hover(s.Background(uColorSecHov)),
		s.Pressed(s.Background(uColorSecPrs)),
	)
}

func uSubtleBtn() s.Attr {
	return s.Of(
		s.Height(36),
		s.PaddingX(10),
		s.Radius(6),
		s.BorderWidth(0),
		s.Background(s.RGBA(0, 0, 0, 0)),
		s.TextColor(uColorMuted),
		s.FontSize(12),
		s.Hover(s.Background(uColorSecBg), s.TextColor(uColorText)),
	)
}

func (u *Controller) deferCurrent() {
	if u.current.version == "" {
		return
	}
	u.prefs.Deferred = u.current.version
	u.prefs.Later = time.Now().Add(6 * time.Hour)
	u.save()
	u.reset()
}

// Dialogs renders Soryvu's themed in-app update modals over the active window.
// Call it once near the root of both desktop and mobile views.
func (u *Controller) Dialogs() {
	ui.Dialog(u.promptOpen, func(panel ui.Element) {
		panel.Style(
			s.Padding(22),
			s.Gap(14),
			s.Radius(12),
			s.Background(uColorCard),
			s.BorderWidth(1),
			s.BorderColor(uColorBorder),
			s.MaxWidth(460),
		)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Box().Style(
				s.Width(40),
				s.Height(40),
				s.Radius(10),
				s.Background(uColorAccentTnt),
				s.BorderWidth(1),
				s.BorderColor(uColorAccentLn),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Shrink(0),
			).Children(func() {
				ui.Icon(uIconDownload).Style(s.Width(20), s.Height(20), s.TextColor(uColorAccent))
			})
			ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Text("Pembaruan Tersedia").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(uColorText))
				ui.Text(func() string {
					return "v" + Version + "  →  v" + u.modalVer.Get() + "  ·  " + u.modalSize.Get()
				}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(uColorAccent), s.FontFeatures("tnum"))
			})
		})
		ui.Box().Style(
			s.Width(s.Fill),
			s.MaxHeight(190),
			s.Padding(12),
			s.Radius(8),
			s.Background(uColorSubtle),
			s.BorderWidth(1),
			s.BorderColor(uColorDivider),
		).Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(166)).Children(func() {
				ui.Text(func() string { return u.modalNotes.Get() }).Style(s.FontSize(12), s.TextColor(uColorMuted), s.LineHeight(1.45))
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button("Lewati versi").Style(uSubtleBtn()).OnClick(func() {
				u.promptOpen.Set(false)
				if u.current.version != "" {
					u.prefs.Skip = u.current.version
					u.save()
					u.reset()
				}
			})
			ui.Spacer()
			ui.Button("Nanti").Style(uSecondaryBtn()).OnClick(func() {
				u.promptOpen.Set(false)
				u.deferCurrent()
			})
			ui.Button("Unduh").Style(uPrimaryBtn()).OnClick(func() {
				o := u.current
				u.promptOpen.Set(false)
				if o.url != "" {
					u.fetch(o)
				}
			})
		})
	})

	ui.Dialog(u.installOpen, func(panel ui.Element) {
		panel.Style(
			s.Padding(22),
			s.Gap(14),
			s.Radius(12),
			s.Background(uColorCard),
			s.BorderWidth(1),
			s.BorderColor(uColorBorder),
			s.MaxWidth(420),
		)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Box().Style(
				s.Width(40),
				s.Height(40),
				s.Radius(10),
				s.Background(uColorAccentTnt),
				s.BorderWidth(1),
				s.BorderColor(uColorAccentLn),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Shrink(0),
			).Children(func() {
				ui.Icon(uIconShield).Style(s.Width(20), s.Height(20), s.TextColor(uColorAccent))
			})
			ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
				ui.Text("Paket Terverifikasi").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(uColorText))
				ui.Text("Tanda tangan Ed25519 valid").Style(s.FontSize(12), s.TextColor(uColorAccent))
			})
		})
		msg := "Soryvu akan ditutup sementara untuk pemasangan. Pilih jalankan Soryvu di akhir installer."
		if runtime.GOOS == "android" {
			msg = "Konfirmasi pemasangan di Android. Izinkan pemasangan dari Soryvu bila diminta."
		}
		ui.Text(msg).Style(s.FontSize(13), s.TextColor(uColorMuted), s.LineHeight(1.45))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Nanti").Style(uSecondaryBtn()).OnClick(func() {
				u.installOpen.Set(false)
			})
			ui.Button("Pasang sekarang").Style(uPrimaryBtn()).OnClick(func() {
				u.installOpen.Set(false)
				u.confirmInstall()
			})
		})
	})
}

func (u *Controller) Label() string { return u.label.Get() }

func (u *Controller) Check() {
	if u.cancel != nil {
		u.cancel()
		return
	}
	if u.ready != "" {
		u.install()
		return
	}
	if u.current.version != "" {
		u.prompt()
		return
	}
	u.check(true)
}

func (u *Controller) reset() {
	u.current = offer{}
	u.label.Set("Cek pembaruan")
}

func (u *Controller) check(manual bool) {
	if u.ready != "" || u.promptOpen.Peek() || u.installOpen.Peek() || u.checking || u.cancel != nil || !manual && u.prefs.Disabled {
		return
	}
	u.checking = true
	if manual {
		u.label.Set("Memeriksa...")
		u.setNote("info", "Memeriksa pembaruan di GitHub Releases…")
	}
	go func() {
		o, e := checkWithFallback(&http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, runtime.GOOS)
		mygo.RunOnMain(func() {
			u.checking = false
			if e != nil || o.url == "" {
				if manual {
					u.reset()
					if e != nil {
						u.setNote("warning", e.Error())
					} else {
						u.setNote("success", "Soryvu sudah menggunakan versi terbaru (v"+Version+").")
					}
				}
				return
			}
			if !manual && !u.prefs.allow(o.version, time.Now()) {
				return
			}
			u.current = o
			u.label.Set("Update v" + o.version + " tersedia")
			u.setNote("success", "Pembaruan v"+o.version+" tersedia untuk diunduh.")
			if manual || !u.active() && runtime.GOOS == "windows" {
				u.prompt()
			}
		})
	}()
}

// PreviewPrompt opens the update-available modal with sample data (used by UI preview tests).
func (u *Controller) PreviewPrompt(version string, size int64, notes string) {
	u.current = offer{version: version, size: size, notes: notes}
	u.prompt()
}

// PreviewNote sets the inline status banner (used by UI preview tests).
func (u *Controller) PreviewNote(kind, msg string) {
	u.setNote(kind, msg)
}

// PreviewInstall opens the ready-to-install modal (used by UI preview tests).
func (u *Controller) PreviewInstall() {
	u.promptOpen.Set(false)
	u.ready = "preview.exe"
	u.installOpen.Set(true)
}

func (u *Controller) prompt() {
	if u.current.version == "" {
		return
	}
	u.modalVer.Set(u.current.version)
	u.modalSize.Set(fmt.Sprintf("%.1f MiB", float64(u.current.size)/(1<<20)))
	u.modalNotes.Set(cleanNotes(u.current.notes))
	u.promptOpen.Set(true)
}

func (u *Controller) fetch(o offer) {
	dir, e := mygo.App.Path(mygo.PathCache)
	if e != nil {
		u.setNote("error", "Direktori cache tidak tersedia.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	u.progress.Set(0)
	u.label.Set("Unduh 0% | Batal")
	u.setNote("info", "Mengunduh pembaruan v"+o.version+"…")
	go func() {
		cleanupStaleUpdates(dir, Version, time.Now(), true)
		path, e := download(ctx, downloadClient(), o, dir, encodedKey, func(n int) {
			mygo.RunOnMain(func() {
				u.progress.Set(float64(n) / 100)
				u.label.Set(fmt.Sprintf("Unduh %d%% | Batal", n))
			})
		})
		mygo.RunOnMain(func() {
			u.progress.Set(-1)
			u.cancel = nil
			u.label.Set("Update v" + o.version + " tersedia")
			defer cancel()
			if ctx.Err() != nil {
				if path != "" {
					removePackage(path)
				}
				u.setNote("info", "Unduhan pembaruan dibatalkan.")
				return
			}
			if e != nil {
				u.setNote("error", "Unduhan gagal: "+e.Error())
				return
			}
			u.ready = path
			u.label.Set("Pasang v" + o.version)
			u.setNote("success", "Paket v"+o.version+" siap dipasang.")
			if !u.active() {
				u.install()
			}
		})
	}()
}

func removePackage(path string) {
	if path == "" {
		return
	}
	os.Remove(path + ".sig")
	os.Remove(path)
	dir := filepath.Dir(path)
	if strings.HasPrefix(filepath.Base(dir), updateDirPrefix) {
		os.RemoveAll(dir)
	}
}

func (u *Controller) install() {
	if u.installOpen.Peek() || u.ready == "" {
		return
	}
	if u.active != nil && u.active() {
		u.setNote("warning", "Akhiri pemutaran dan putuskan sesi LAN sebelum memasang.")
		return
	}
	u.installOpen.Set(true)
}

func (u *Controller) confirmInstall() {
	if u.ready == "" || (u.active != nil && u.active()) {
		return
	}
	if !verifiedFile(u.ready, u.current, encodedKey) {
		u.setNote("error", "Paket berubah setelah diunduh. Silakan unduh ulang.")
		removePackage(u.ready)
		u.ready = ""
		u.reset()
		return
	}
	if mygo.Shell.OpenPath(u.ready) != nil {
		u.setNote("error", "Installer tidak dapat dibuka.")
		return
	}
	if runtime.GOOS == "windows" {
		mygo.App.Quit()
	}
}
