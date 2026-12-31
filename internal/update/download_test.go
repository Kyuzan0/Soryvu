package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPolicies(t *testing.T) {
	now := time.Now()
	p := preferences{Skip: "1.1.0", Deferred: "1.2.0", Later: now.Add(time.Hour)}
	if p.allow("1.1.0", now) || p.allow("1.2.0", now) || !p.allow("1.2.0", p.Later) || !p.allow("1.3.0", now) {
		t.Fatal("reminder")
	}
	p.Disabled = true
	if p.allow("1.3.0", now) {
		t.Fatal("disabled")
	}
}
func TestSignedUpdate(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	key := base64.StdEncoding.EncodeToString(pub)
	payload := "test data"
	o := offer{url: releases + "/download/v1.0.0/test.apk", name: "test.apk", size: int64(len(payload))}
	sig := ed25519.Sign(priv, []byte(fmt.Sprintf("Soryvu-v1 %s %x", o.name, sha256.Sum256([]byte(payload)))))
	c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		body := payload
		if strings.HasSuffix(r.URL.Path, ".sig") {
			body = string(sig)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	dir := t.TempDir()
	progress := 0
	get := func() (string, error) {
		return download(context.Background(), c, o, dir, key, func(n int) { progress = n })
	}
	path, e := get()
	if e != nil || progress != 100 || !verifiedFile(path, o, key) {
		t.Fatal(e, progress)
	}
	os.WriteFile(path, []byte("bad"), 0600)
	if verifiedFile(path, o, key) {
		t.Fatal("modified after download")
	}
	removePackage(path)
	for _, s := range []string{"bad", "fake data", "test data!"} {
		payload = s
		if _, e = get(); e == nil {
			t.Fatal("invalid download accepted")
		}
	}
	payload = "test data"
	o.name = "other.apk"
	if _, e = get(); e == nil {
		t.Fatal("renamed update accepted")
	}
	o.name = "test.apk"
	sig[1] ^= 1
	if _, e = get(); e == nil {
		t.Fatal("wrong signature accepted")
	}
	if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
		t.Fatal("partial download retained")
	}
}

func TestReleaseSigner(t *testing.T) {
	dir := t.TempDir()
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	key := base64.StdEncoding.EncodeToString(pub)
	der, e := x509.MarshalPKCS8PrivateKey(priv)
	if e != nil {
		t.Fatal(e)
	}
	script, e := filepath.Abs("../../scripts/sign-updates.mjs")
	if e != nil {
		t.Fatal(e)
	}
	write := func(name, data string) {
		path := filepath.Join(dir, name)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("internal/update/version.json", string(manifest))
	write("internal/update/public.txt", key)
	names := []string{"soryvu-setup-" + Version + "-amd64.exe", "soryvu-mobile-" + Version + ".apk"}
	for _, name := range names {
		write(name, "demo")
	}
	cmd := exec.Command("node", script, dir)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "SORYVU_UPDATE_SIGNING_KEY="+base64.StdEncoding.EncodeToString(der))
	if e := cmd.Run(); e != nil {
		t.Fatal(e)
	}
	for _, name := range names {
		if !verifiedFile(filepath.Join(dir, name), offer{name: name, size: 4}, key) {
			t.Fatal(name)
		}
	}
}
