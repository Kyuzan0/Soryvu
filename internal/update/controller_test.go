package update

import (
	"testing"
	"time"
)

func TestControllerPreferencesAndReset(t *testing.T) {
	now := time.Now()
	p := preferences{Skip: "0.9.0", Deferred: "0.8.0", Later: now.Add(time.Hour)}
	if p.allow("0.9.0", now) {
		t.Fatal("skipped version should be blocked")
	}
	if p.allow("0.8.0", now) {
		t.Fatal("deferred version should be blocked before Later")
	}
	if !p.allow("0.8.0", now.Add(2*time.Hour)) {
		t.Fatal("deferred version should be allowed after Later")
	}
	if !p.allow("0.9.1", now) {
		t.Fatal("unrelated newer version should be allowed")
	}
	p.Disabled = true
	if p.allow("0.9.1", now) {
		t.Fatal("disabled preferences should block all prompts")
	}

	c := New()
	want := "v" + Version + " | Cek update"
	if got := c.Label(); got != want {
		t.Fatalf("Label() = %q, want %q", got, want)
	}
	c.current = offer{version: "9.9.9"}
	c.label.Set("Update v9.9.9 tersedia")
	c.reset()
	if c.current.version != "" || c.Label() != want {
		t.Fatalf("reset() left state current=%+v label=%q", c.current, c.Label())
	}

	cancelled := false
	c.cancel = func() { cancelled = true }
	c.Check()
	if !cancelled {
		t.Fatal("Check() should cancel active download")
	}
	c.Stop()
}
