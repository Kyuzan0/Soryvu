package update

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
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
	prefs            preferences
	file             string
	label            *ui.Signal[string]
	progress         *ui.Signal[float64]
	auto             *ui.Signal[bool]
	checking, dialog bool
	cancel           context.CancelFunc
	current          offer
	ready            string
	active           func() bool
	done             chan struct{}
}

func New() *Controller {
	return &Controller{label: ui.NewSignal("v" + Version + " | Cek update"), progress: ui.NewSignal(-1.0), auto: ui.NewSignal(true), done: make(chan struct{})}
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
	u.label.Set("v" + Version + " | Cek update")
}
func (u *Controller) check(manual bool) {
	if u.ready != "" || u.dialog || u.checking || u.cancel != nil || !manual && u.prefs.Disabled {
		return
	}
	u.checking = true
	if manual {
		u.label.Set("Memeriksa...")
	}
	go func() {
		o, e := check(&http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, runtime.GOOS)
		mygo.RunOnMain(func() {
			u.checking = false
			if e != nil || o.url == "" {
				if manual {
					u.reset()
					msg := "Versi sudah terbaru."
					if e != nil {
						msg = e.Error()
					}
					info(msg)
				}
				return
			}
			if !manual && !u.prefs.allow(o.version, time.Now()) {
				return
			}
			u.current = o
			u.label.Set("Update v" + o.version + " tersedia")
			if manual || !u.active() && runtime.GOOS == "windows" {
				u.prompt()
			}
		})
	}()
}
func info(msg string) {
	mygo.Dialog.Message(mygo.MessageOptions{Title: "Soryvu v" + Version, Message: msg})
}
func (u *Controller) prompt() {
	if u.dialog {
		return
	}
	u.dialog = true
	defer func() { u.dialog = false }()
	o := u.current
	notes := []rune(o.notes)
	if len(notes) > 500 {
		notes = append(notes[:500], []rune("...")...)
	}
	r, e := mygo.Dialog.Message(mygo.MessageOptions{Title: "Pembaruan Soryvu", Message: fmt.Sprintf("v%s ke v%s (%.1f MiB)", Version, o.version, float64(o.size)/(1<<20)), Detail: string(notes), Buttons: []string{"Unduh", "Nanti", "Lewati versi"}, CancelButton: 1, DefaultButton: 1})
	if e != nil {
		return
	}
	switch r.Button {
	case 0:
		u.fetch(o)
	case 2:
		u.prefs.Skip = o.version
		u.save()
		u.reset()
	default:
		u.prefs.Deferred = o.version
		u.prefs.Later = time.Now().Add(6 * time.Hour)
		u.save()
		u.reset()
	}
}
func (u *Controller) fetch(o offer) {
	dir, e := mygo.App.Path(mygo.PathCache)
	if e != nil {
		info("Cache tidak tersedia.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	u.progress.Set(0)
	u.label.Set("Unduh 0% | Batal")
	go func() {
		path, e := download(ctx, downloadClient(), o, dir, encodedKey, func(n int) {
			mygo.RunOnMain(func() { u.progress.Set(float64(n) / 100); u.label.Set(fmt.Sprintf("Unduh %d%% | Batal", n)) })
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
				return
			}
			if e != nil {
				info("Unduhan gagal: " + e.Error())
				return
			}
			u.ready = path
			u.label.Set("Pasang v" + o.version)
			if !u.active() {
				u.install()
			}
		})
	}()
}
func removePackage(path string) {
	os.Remove(path + ".sig")
	os.Remove(path)
	os.Remove(filepath.Dir(path))
}
func (u *Controller) install() {
	if u.dialog {
		return
	}
	if u.active() {
		info("Akhiri pemutaran dan putuskan sesi LAN sebelum memasang.")
		return
	}
	u.dialog = true
	defer func() { u.dialog = false }()
	msg := "Soryvu akan ditutup untuk pemasangan. Pilih jalankan Soryvu di akhir installer."
	if runtime.GOOS == "android" {
		msg = "Konfirmasi pemasangan di Android. Izinkan pemasangan dari Soryvu bila diminta."
	}
	r, e := mygo.Dialog.Message(mygo.MessageOptions{Title: "Paket terverifikasi", Message: msg, Buttons: []string{"Pasang", "Nanti"}, CancelButton: 1, DefaultButton: 1})
	if e != nil || r.Button != 0 || u.active() {
		return
	}
	if !verifiedFile(u.ready, u.current, encodedKey) {
		info("Paket berubah. Unduh ulang.")
		removePackage(u.ready)
		u.ready = ""
		u.reset()
		return
	}
	if mygo.Shell.OpenPath(u.ready) != nil {
		info("Installer tidak dapat dibuka.")
		return
	}
	if runtime.GOOS == "windows" {
		mygo.App.Quit()
	}
}
