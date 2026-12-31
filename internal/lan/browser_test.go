package lan

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"soryvu/internal/audio"
	"testing"
	"time"
)

func TestWebReceiver(t *testing.T) {
	if os.Getenv("SORYVU_BROWSER_TEST") != "1" {
		t.Skip("requires Playwright and Edge")
	}
	h := New()
	srv := httptest.NewTLSServer(h)
	defer srv.Close()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		pcm := audio.Demo()[44:]
		tick := time.NewTicker(LiveBlock)
		defer tick.Stop()
		i := 0
		for {
			select {
			case <-stop:
				return
			case ts := <-tick.C:
				h.Push(pcm[i:i+LiveBytes], ts)
				i = (i + LiveBytes) % len(pcm)
			}
		}
	}()
	// This test-only controller is bound to loopback, never registered in the app.
	ctrl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := h.Peers()
		switch r.URL.Path {
		case "/approve":
			h.Decide(p.Code, true)
			io.WriteString(w, p.Code)
		case "/reject":
			h.Decide(p.Code, false)
		case "/live":
			h.Live()
		case "/sync":
			h.beginLive(true)
		case "/play":
			h.File(audio.Demo()[44:], 48000, 2, time.Now().Add(Lead), 0)
		case "/pause":
			h.Idle()
		}
	}))
	defer ctrl.Close()
	cmd := exec.Command("python", "../../tests/browser.py", srv.URL, ctrl.URL)
	data, e := cmd.CombinedOutput()
	t.Log(string(data))
	if e != nil {
		t.Fatal(e)
	}
}
