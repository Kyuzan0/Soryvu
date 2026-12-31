package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxPackage = 256 << 20

//go:embed public.txt
var encodedKey string
var (
	invalid       = errors.New("Tanda tangan atau ukuran paket tidak valid")
	errBadSig     = errors.New("Verifikasi tanda tangan Ed25519 gagal. Pastikan memakai rilis publik terbaru.")
	errBadSize    = errors.New("Ukuran paket unduhan tidak sesuai.")
	errCacheWrite = errors.New("Gagal menyiapkan direktori cache pembaruan.")
)

func get(ctx context.Context, c *http.Client, url string) (io.ReadCloser, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	res, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, errors.New("aset tidak tersedia")
	}
	return res.Body, nil
}
func downloadClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 5 || req.URL.Scheme != "https" || req.URL.User != nil || (host != "github.com" && !strings.HasSuffix(host, ".githubusercontent.com")) {
			return invalid
		}
		return nil
	}}
}

type meter struct {
	n, total int64
	last     int
	notify   func(int)
}

func (m *meter) Write(p []byte) (int, error) {
	m.n += int64(len(p))
	percent := int(m.n * 100 / m.total)
	if percent > m.last && percent <= 100 {
		m.notify(percent)
		m.last = percent
	}
	return len(p), nil
}
func download(ctx context.Context, c *http.Client, o offer, dir, key string, notify func(int)) (string, error) {
	pub, e := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if e != nil || len(pub) != ed25519.PublicKeySize || o.size <= 0 || o.size > maxPackage {
		return "", invalid
	}
	sigBody, e := get(ctx, c, o.url+".sig")
	if e != nil {
		return "", e
	}
	sig, e := io.ReadAll(io.LimitReader(sigBody, ed25519.SignatureSize+1))
	sigBody.Close()
	if e != nil || len(sig) != ed25519.SignatureSize {
		return "", errBadSig
	}
	body, e := get(ctx, c, o.url)
	if e != nil {
		return "", e
	}
	defer body.Close()
	if e = os.MkdirAll(dir, 0o700); e != nil {
		return "", errCacheWrite
	}
	tmp, e := os.MkdirTemp(dir, "soryvu-update-")
	if e != nil {
		return "", errCacheWrite
	}
	ok := false
	path := filepath.Join(tmp, o.name)
	defer func() {
		if !ok {
			os.Remove(path + ".sig")
			os.Remove(path)
			os.Remove(tmp)
		}
	}()
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash, &meter{total: o.size, notify: notify}), io.LimitReader(body, o.size+1))
	closeErr := f.Close()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if e != nil || closeErr != nil {
		return "", errors.New("Unduhan terputus atau gagal ditulis ke disk.")
	}
	if n != o.size {
		return "", errBadSize
	}
	message := fmt.Sprintf("Soryvu-v1 %s %x", o.name, hash.Sum(nil))
	if !ed25519.Verify(pub, []byte(message), sig) {
		return "", errBadSig
	}
	if e = os.WriteFile(path+".sig", sig, 0600); e != nil {
		return "", e
	}
	ok = true
	return path, nil
}

func verifiedFile(path string, o offer, keyText string) bool {
	key, e := base64.StdEncoding.DecodeString(strings.TrimSpace(keyText))
	if e != nil || len(key) != ed25519.PublicKeySize || filepath.Base(path) != o.name {
		return false
	}
	sig, e := os.ReadFile(path + ".sig")
	if e != nil {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	hash := sha256.New()
	n, e := io.Copy(hash, io.LimitReader(f, o.size+1))
	return e == nil && n == o.size && ed25519.Verify(key, []byte(fmt.Sprintf("Soryvu-v1 %s %x", o.name, hash.Sum(nil))), sig)
}
