package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type mobilePrefs struct {
	Palette string  `json:"palette,omitempty"`
	Volume  float64 `json:"volume"`
	Trim    float64 `json:"trim"`
	Channel int     `json:"channel"`
}

func defaultMobilePrefs() mobilePrefs {
	return mobilePrefs{Volume: 0.5, Trim: 0, Channel: 0}
}

func mobilePrefsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Soryvu", "mobile-prefs.json"), nil
}

func loadMobilePrefs(path string) mobilePrefs {
	p := defaultMobilePrefs()
	if path == "" {
		return p
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	raw := p
	if json.Unmarshal(data, &raw) != nil {
		return p
	}
	p.Palette = palettes[paletteIndex(raw.Palette)].name
	if raw.Volume >= 0 && raw.Volume <= 1 {
		p.Volume = raw.Volume
	}
	if raw.Trim >= -10 && raw.Trim <= 350 {
		p.Trim = raw.Trim
	}
	if raw.Channel >= 0 && raw.Channel <= 3 {
		p.Channel = raw.Channel
	}
	return p
}

func saveMobilePrefs(path string, p mobilePrefs) {
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, err := json.Marshal(p)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}
