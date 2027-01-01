package update

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPackageVersion(t *testing.T) {
	cases := []struct {
		name string
		want string
		ok   bool
	}{
		{"soryvu-setup-0.6.2-amd64.exe", "0.6.2", true},
		{"soryvu-mobile-0.6.2.apk", "0.6.2", true},
		{"soryvu-setup-0.6.2-amd64.exe.sig", "", false},
		{"soryvu-setup-invalid-amd64.exe", "", false},
		{"android-v1.dpapi", "", false},
	}
	for _, tc := range cases {
		got, ok := packageVersion(tc.name)
		if ok != tc.ok || got != tc.want {
			t.Errorf("packageVersion(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestCleanupStaleUpdatesStartupSweep(t *testing.T) {
	cache := t.TempDir()
	now := time.Now()

	// Sibling Signing/ directory must never be touched.
	signingDir := filepath.Join(cache, "Signing")
	signingFile := filepath.Join(signingDir, "updates-v1.dpapi")
	if err := os.MkdirAll(signingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signingFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Non-directory file matching prefix must not be touched.
	prefixedFile := filepath.Join(cache, "soryvu-update-file.txt")
	if err := os.WriteFile(prefixedFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Installed version (== current) on Windows -> must be removed.
	sameWin := filepath.Join(cache, "soryvu-update-100")
	mustWriteFile(t, filepath.Join(sameWin, "soryvu-setup-0.6.2-amd64.exe"), []byte("x"))
	mustWriteFile(t, filepath.Join(sameWin, "soryvu-setup-0.6.2-amd64.exe.sig"), []byte("s"))

	// Older version (< current) on Android -> must be removed.
	olderApk := filepath.Join(cache, "soryvu-update-101")
	mustWriteFile(t, filepath.Join(olderApk, "soryvu-mobile-0.5.1.apk"), []byte("x"))

	// Fresh newer version (> current, < 24h) -> must be kept.
	freshNew := filepath.Join(cache, "soryvu-update-102")
	mustWriteFile(t, filepath.Join(freshNew, "soryvu-setup-0.6.3-amd64.exe"), []byte("x"))

	// Forgotten newer/unrecognized directory (> 24h) -> must be removed.
	staleNew := filepath.Join(cache, "soryvu-update-103")
	mustWriteFile(t, filepath.Join(staleNew, "soryvu-setup-0.6.3-amd64.exe"), []byte("x"))
	oldTime := now.Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(staleNew, "soryvu-setup-0.6.3-amd64.exe"), oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(staleNew, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	cleanupStaleUpdates(cache, "0.6.2", now)

	assertExists(t, signingFile)
	assertExists(t, prefixedFile)
	assertExists(t, freshNew)
	assertMissing(t, sameWin)
	assertMissing(t, olderApk)
	assertMissing(t, staleNew)
}

func TestCleanupPreservesConcurrentDownloadsAndSigning(t *testing.T) {
	cache := t.TempDir()
	signingDir := filepath.Join(cache, "Signing")
	signingFile := filepath.Join(signingDir, "android-v1.dpapi")
	mustWriteFile(t, signingFile, []byte("keep"))

	freshNew := filepath.Join(cache, "soryvu-update-102")
	mustWriteFile(t, filepath.Join(freshNew, "soryvu-setup-0.6.3-amd64.exe"), []byte("x"))

	cleanupStaleUpdates(cache, "0.6.2", time.Now())

	assertExists(t, signingFile)
	assertExists(t, freshNew)
}

func TestRemovePackageGuardsParentDir(t *testing.T) {
	base := t.TempDir()

	// Remove only the package and signature.
	updDir := filepath.Join(base, "soryvu-update-123")
	pkg := filepath.Join(updDir, "soryvu-setup-0.6.3-amd64.exe")
	mustWriteFile(t, pkg, []byte("x"))
	mustWriteFile(t, pkg+".sig", []byte("s"))
	mustWriteFile(t, filepath.Join(updDir, "leftover.tmp"), []byte("t"))

	removePackage(pkg)
	assertMissing(t, pkg)
	assertMissing(t, pkg+".sig")
	assertExists(t, filepath.Join(updDir, "leftover.tmp"))

	// Non-prefixed dir must NOT be deleted when removePackage is called on a file inside it.
	safeDir := filepath.Join(base, "Signing")
	otherPkg := filepath.Join(safeDir, "pkg.exe")
	keepFile := filepath.Join(safeDir, "updates-v1.dpapi")
	mustWriteFile(t, otherPkg, []byte("x"))
	mustWriteFile(t, keepFile, []byte("keep"))

	removePackage(otherPkg)
	assertMissing(t, otherPkg)
	assertExists(t, keepFile)
}

func TestSweepPreservesUnrelatedAndActiveFiles(t *testing.T) {
	cache := t.TempDir()
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	dir, err := os.MkdirTemp(cache, updateDirPrefix)
	if err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(dir, "soryvu-mobile-0.6.2.apk")
	downloading := filepath.Join(dir, "soryvu-mobile-0.6.4.apk")
	other := filepath.Join(dir, "notes.txt")
	userFile := filepath.Join(cache, "soryvu-update-backup", "soryvu-mobile-0.6.2.apk")
	for _, path := range []string{installed, downloading, other, userFile} {
		mustWriteFile(t, path, []byte("test"))
	}
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}
	cleanupStaleUpdates(cache, "0.6.2", now)
	assertMissing(t, installed)
	assertExists(t, downloading)
	assertExists(t, other)
	assertExists(t, userFile)
}

func mustWriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist, got err: %v", path, err)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed, got err: %v", path, err)
	}
}
