package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownloadCreatesMissingCacheDirAndReportsBadSig(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	payload := []byte("hello-package")
	badSig := make([]byte, ed25519.SignatureSize)

	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := payload
		if strings.HasSuffix(r.URL.Path, ".sig") {
			body = badSig
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(bytes.NewReader(body)),
			Header:     make(http.Header),
		}, nil
	})}

	missingDir := filepath.Join(t.TempDir(), "nested", "cache")
	o := offer{version: "0.5.1", name: "test.apk", url: "https://github.com/Kyuzan0/Soryvu/releases/download/v0.5.1/test.apk", size: int64(len(payload))}
	_, err = download(context.Background(), client, o, missingDir, pubB64, func(int) {})
	if err == nil || !strings.Contains(err.Error(), "Ed25519") {
		t.Fatalf("expected Ed25519 signature error, got %v", err)
	}
	if _, statErr := os.Stat(missingDir); statErr != nil {
		t.Fatalf("expected missing cache dir to be created: %v", statErr)
	}
}

func TestControllerSaveCreatesParentDir(t *testing.T) {
	c := New()
	c.save()
	if c.Label() != "Setelan gagal disimpan" {
		t.Fatalf("expected save failure when file path is empty, got %q", c.Label())
	}

	c = New()
	c.file = filepath.Join(t.TempDir(), "missing", "updates.json")
	c.prefs.Disabled = true
	c.save()
	if _, err := os.Stat(c.file); err != nil {
		t.Fatalf("expected updates.json to be written: %v", err)
	}
}
