package update

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		os, tag, file      string
		status             int
		wantErr, available bool
	}{
		{"android", "v99.1.2", "soryvu-mobile-99.1.2.apk", 200, false, true},
		{"windows", "v99.1.2", "soryvu-setup-99.1.2-amd64.exe", 200, false, true},
		{"windows", "v99.1.2", "other.exe", 200, true, false},
		{"android", "v" + Version, "", 200, false, false},
		{"android", "v0.1.0", "", 200, false, false},
		{"android", "v99.1.2-beta", "", 200, true, false},
		{"android", "v99.1.2", "", 404, true, false},
		{"android", "v99.1.2", "", 429, true, false},
	} {
		c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != api || r.Header.Get("Authorization") != "" {
				t.Fatal("unexpected endpoint")
			}
			body := fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":%q,"state":"uploaded","size":123,"browser_download_url":"https://invalid.example/"}]}`, tc.tag, tc.file)
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		o, e := check(c, tc.os)
		if (e != nil) != tc.wantErr || (o.url != "") != tc.available || tc.available && o.url != releases+"/download/"+tc.tag+"/"+tc.file {
			t.Fatal(tc, o, e)
		}
	}
}
func TestVersion(t *testing.T) {
	for _, v := range []string{"1.100.0", "0.0.100", "0.0.0", "0.02.0", "1.0", "210000.0.0"} {
		if _, ok := code(v); ok {
			t.Fatal(v)
		}
	}
	if a, _ := code("0.10.0"); a != 1000 {
		t.Fatal(a)
	}
}
