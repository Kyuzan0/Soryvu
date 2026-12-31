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

	notes := cleanNotes("## Soryvu v0.5.3\n\n### Perbaikan\n- **Updater:** modal in-app `ui.Dialog`.\n")
	if notes != "Perbaikan\n• Updater: modal in-app ui.Dialog." {
		t.Fatalf("unexpected cleanNotes output: %q", notes)
	}
	if got := cleanNotes(""); got == "" {
		t.Fatal("expected fallback text for empty release notes")
	}

	c.current = offer{version: "0.5.3", size: 5 << 20, notes: "### Baru\n- Modal baru"}
	c.prompt()
	if !c.promptOpen.Peek() || c.modalVer.Peek() != "0.5.3" || c.modalSize.Peek() != "5.0 MiB" {
		t.Fatalf("prompt() did not open modal cleanly: open=%v ver=%q size=%q", c.promptOpen.Peek(), c.modalVer.Peek(), c.modalSize.Peek())
	}

	c.ready = "dummy.exe"
	c.active = func() bool { return true }
	c.install()
	if c.installOpen.Peek() || c.noteKind.Peek() != "warning" {
		t.Fatalf("install() should warn instead of opening while active: open=%v kind=%q", c.installOpen.Peek(), c.noteKind.Peek())
	}
	c.active = func() bool { return false }
	c.install()
	if !c.installOpen.Peek() {
		t.Fatal("install() should open modal when idle")
	}
	c.Stop()
}
