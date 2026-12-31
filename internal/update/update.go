// Package update checks public releases on explicit user request.
package update

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

const repo = "Kyuzan0/Soryvu"
const releases = "https://github.com/" + repo + "/releases"
const api = "https://api.github.com/repos/" + repo + "/releases/latest"

//go:embed version.json
var manifest []byte
var Version = func() string {
	var m struct{ Version string }
	if json.Unmarshal(manifest, &m) != nil {
		panic("manifest versi tidak valid")
	}
	if _, ok := code(m.Version); !ok {
		panic("versi tidak valid")
	}
	return m.Version
}()
var busy atomic.Bool

// Match MyGo's Android versionCode without collisions between components.
func code(v string) (int, bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return 0, false
	}
	n := 0
	for i, p := range parts {
		x, e := strconv.Atoi(p)
		if e != nil || x < 0 || strconv.Itoa(x) != p || x > 209999 || i > 0 && x > 99 {
			return 0, false
		}
		n = n*100 + x
	}
	return n, n > 0
}

type offer struct{ version, url string }

func check(client *http.Client, platform string) (offer, error) {
	res, e := client.Get(api)
	if e != nil {
		return offer{}, errors.New("GitHub tidak dapat dijangkau. Periksa koneksi internet.")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 404:
		return offer{}, errors.New("Rilis publik belum tersedia.")
	case 403, 429:
		return offer{}, errors.New("Akses GitHub dibatasi. Coba lagi nanti.")
	case 200:
	default:
		return offer{}, fmt.Errorf("GitHub mengembalikan HTTP %d.", res.StatusCode)
	}
	var r struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct {
			Name, State string
			Size        int64
		}
	}
	err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&r)
	v, ok := strings.CutPrefix(r.Tag, "v")
	next, valid := code(v)
	if err != nil || !ok || !valid || r.Draft || r.Prerelease {
		return offer{}, errors.New("Metadata rilis stabil tidak valid.")
	}
	current, _ := code(Version)
	if next <= current {
		return offer{}, nil
	}
	name := "soryvu-setup-" + v + "-amd64.exe"
	if platform == "android" {
		name = "soryvu-mobile-" + v + ".apk"
	}
	for _, a := range r.Assets {
		if a.Name == name && a.State == "uploaded" && a.Size > 0 {
			return offer{v, releases + "/download/v" + v + "/" + name}, nil
		}
	}
	return offer{}, errors.New("Paket untuk perangkat ini belum tersedia.")
}
func Check() {
	if !busy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		o, e := check(&http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, runtime.GOOS)
		mygo.RunOnMain(func() {
			defer busy.Store(false)
			opts := mygo.MessageOptions{Title: "Soryvu v" + Version, Message: "Anda sudah memakai versi terbaru.", Buttons: []string{"Tutup"}}
			if e != nil {
				opts.Message = e.Error()
			} else if o.url != "" {
				opts.Message = "Soryvu v" + o.version + " tersedia"
				opts.Detail = "Unduh melalui browser dan pasang setelah sesi audio selesai."
				opts.Buttons = []string{"Unduh", "Catatan rilis", "Nanti"}
				opts.CancelButton = 2
			}
			result, err := mygo.Dialog.Message(opts)
			if err != nil || o.url == "" || result.Button < 0 || result.Button > 1 {
				return
			}
			url := o.url
			if result.Button == 1 {
				url = releases + "/tag/v" + o.version
			}
			if mygo.Shell.OpenExternal(url) != nil {
				mygo.Dialog.Message(mygo.MessageOptions{Message: "Buka " + releases + " di browser."})
			}
		})
	}()
}
