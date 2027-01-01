package update

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	updateDirPrefix = "soryvu-update-"
	staleUpdateAge  = 24 * time.Hour
)

// packageVersion extracts a validated x.y.z version from a release asset filename.
func packageVersion(name string) (string, bool) {
	var v string
	switch {
	case strings.HasPrefix(name, "soryvu-setup-") && strings.HasSuffix(name, "-amd64.exe"):
		v = strings.TrimSuffix(strings.TrimPrefix(name, "soryvu-setup-"), "-amd64.exe")
	case strings.HasPrefix(name, "soryvu-mobile-") && strings.HasSuffix(name, ".apk"):
		v = strings.TrimSuffix(strings.TrimPrefix(name, "soryvu-mobile-"), ".apk")
	default:
		return "", false
	}
	if _, ok := code(v); !ok {
		return "", false
	}
	return v, true
}

// cleanupStaleUpdates removes temporary soryvu-update-* directories inside cacheDir
// while leaving all sibling directories (such as Signing/) untouched.
//
// When removeAll is false (startup sweep), a directory is removed if it contains
// a package with version <= currentVersion or if its modification time is older
// than staleUpdateAge (covering empty, interrupted, or forgotten downloads).
// When removeAll is true (before starting a new download), every soryvu-update-*
// directory is removed so at most one downloaded package occupies the cache.
func cleanupStaleUpdates(cacheDir, currentVersion string, now time.Time, removeAll bool) {
	if cacheDir == "" {
		return
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	curCode, curValid := code(currentVersion)
	for _, entry := range entries {
		// entry.IsDir() is false for files and symlinks, keeping traversal safe at depth 1.
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), updateDirPrefix) {
			continue
		}
		dir := filepath.Join(cacheDir, entry.Name())
		if removeAll {
			_ = os.RemoveAll(dir)
			continue
		}
		if shouldRemoveUpdateDir(dir, curCode, curValid, now) {
			_ = os.RemoveAll(dir)
		}
	}
}

func shouldRemoveUpdateDir(dir string, curCode int, curValid bool, now time.Time) bool {
	if curValid {
		if files, err := os.ReadDir(dir); err == nil {
			for _, f := range files {
				if f.IsDir() {
					continue
				}
				if v, ok := packageVersion(f.Name()); ok {
					if pkgCode, valid := code(v); valid && pkgCode <= curCode {
						return true
					}
				}
			}
		}
	}
	if info, err := os.Stat(dir); err == nil && now.Sub(info.ModTime()) > staleUpdateAge {
		return true
	}
	return false
}
