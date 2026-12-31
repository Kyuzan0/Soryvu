package update

import (
	"io"
	"net/http"
	"testing"
)

func TestCheckFallbackOnRateLimit(t *testing.T) {
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	origClient := http.Client{CheckRedirect: noRedirect, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "api.github.com":
			return &http.Response{StatusCode: 403, Body: io.NopCloser(http.NoBody), Header: make(http.Header)}, nil
		case "github.com":
			h := make(http.Header)
			h.Set("Location", "https://github.com/Kyuzan0/Soryvu/releases/tag/v99.9.9")
			return &http.Response{StatusCode: 302, Body: io.NopCloser(http.NoBody), Header: h}, nil
		default:
			return &http.Response{StatusCode: 404, Body: io.NopCloser(http.NoBody), Header: make(http.Header)}, nil
		}
	})}
	if o, ok := checkFallback(&origClient, "windows"); ok || o.version != "" {
		t.Fatalf("expected missing asset HEAD to return false, got %+v ok=%v", o, ok)
	}
	upToDateClient := http.Client{CheckRedirect: noRedirect, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		h.Set("Location", "https://github.com/Kyuzan0/Soryvu/releases/tag/v"+Version)
		return &http.Response{StatusCode: 302, Body: io.NopCloser(http.NoBody), Header: h}, nil
	})}
	o, ok := checkFallback(&upToDateClient, "windows")
	if !ok || o.url != "" {
		t.Fatalf("expected up-to-date fallback to succeed with empty offer, got %+v ok=%v", o, ok)
	}
}
