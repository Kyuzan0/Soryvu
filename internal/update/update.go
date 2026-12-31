// Package update checks public releases and validates platform metadata.
package update

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"strconv"
	"strings"
	"time"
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

type offer struct {
	version, url, name, notes string
	size                      int64
}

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
		return offer{}, errRateLimited
	case 200:
	default:
		return offer{}, fmt.Errorf("GitHub mengembalikan HTTP %d.", res.StatusCode)
	}
	var r struct {
		Tag               string `json:"tag_name"`
		Body              string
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
		if a.Name == name && a.State == "uploaded" && a.Size > 0 && a.Size <= maxPackage {
			return offer{v, releases + "/download/v" + v + "/" + name, name, r.Body, a.Size}, nil
		}
	}
	return offer{}, errors.New("Paket untuk perangkat ini belum tersedia.")
}

var errRateLimited = errors.New("Akses GitHub dibatasi. Coba lagi nanti.")

func checkWithFallback(client *http.Client, platform string) (offer, error) {
	o, err := check(client, platform)
	if errors.Is(err, errRateLimited) {
		if fo, ok := checkFallback(client, platform); ok {
			return fo, nil
		}
	}
	return o, err
}

// checkFallback resolves the latest release tag via the public web redirect
// when the unauthenticated GitHub REST API hits its 60 req/hour IP limit.
func checkFallback(client *http.Client, platform string) (offer, bool) {
	req, err := http.NewRequest("HEAD", releases+"/latest", nil)
	if err != nil {
		return offer{}, false
	}
	res, err := client.Do(req)
	if err != nil {
		return offer{}, false
	}
	res.Body.Close()
	if res.StatusCode < 300 || res.StatusCode >= 400 {
		return offer{}, false
	}
	loc := res.Header.Get("Location")
	_, tag, ok := strings.Cut(loc, "/releases/tag/")
	if !ok {
		return offer{}, false
	}
	tag, _, _ = strings.Cut(tag, "?")
	v, ok := strings.CutPrefix(strings.TrimSpace(tag), "v")
	next, valid := code(v)
	if !ok || !valid {
		return offer{}, false
	}
	current, _ := code(Version)
	if next <= current {
		return offer{}, true
	}
	name := "soryvu-setup-" + v + "-amd64.exe"
	if platform == "android" {
		name = "soryvu-mobile-" + v + ".apk"
	}
	assetURL := releases + "/download/v" + v + "/" + name
	headClient := downloadClient()
	headClient.Timeout = 12 * time.Second
	hres, err := headClient.Head(assetURL)
	if err != nil {
		return offer{}, false
	}
	hres.Body.Close()
	if hres.StatusCode != 200 || hres.ContentLength <= 0 || hres.ContentLength > maxPackage {
		return offer{}, false
	}
	return offer{version: v, url: assetURL, name: name, notes: "", size: hres.ContentLength}, true
}
