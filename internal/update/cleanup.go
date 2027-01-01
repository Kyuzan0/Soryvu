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

// Only sweep directories created by os.MkdirTemp for this updater. Never
// recursively delete a directory, even when its name looks like ours.
func cleanupStaleUpdates(cacheDir, currentVersion string, now time.Time) {
	if cacheDir == "" {
		return
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	current, valid := code(currentVersion)
	for _, entry := range entries {
		suffix, ok := strings.CutPrefix(entry.Name(), updateDirPrefix)
		if !entry.IsDir() || !ok || suffix == "" || strings.Trim(suffix, "0123456789") != "" {
			continue
		}
		dir := filepath.Join(cacheDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		stale := now.Sub(info.ModTime()) > staleUpdateAge
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if !f.Type().IsRegular() {
				continue
			}
			v, ok := packageVersion(strings.TrimSuffix(f.Name(), ".sig"))
			if !ok {
				continue
			}
			version, _ := code(v)
			fi, err := f.Info()
			if err != nil {
				continue
			}
			if (valid && version <= current) || (stale && now.Sub(fi.ModTime()) > staleUpdateAge) {
				_ = os.Remove(filepath.Join(dir, f.Name()))
			}
		}
		if stale || len(files) > 0 {
			_ = os.Remove(dir)
		}
	}
}
