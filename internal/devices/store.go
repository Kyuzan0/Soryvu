// Package devices persists per-device speaker preferences (display name,
// custom alias, last stereo channel, last trim, and last seen timestamp)
// separately from session authentication tokens.
package devices

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// PCDeviceID identifies the local desktop monitor in devices.json.
	PCDeviceID = "PC"
	// MaxDevices bounds the saved device registry size (oldest LastSeenAt evicted).
	MaxDevices = 64

	minInstallIDLen = 16
	maxIDLen        = 64
	maxNameLen      = 64
)

var ErrInvalidDevice = errors.New("data perangkat tidak valid")

// SavedDevice stores remembered preferences for a single speaker device keyed
// by stable installation ID (never by IP address).
type SavedDevice struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Alias       string    `json:"alias,omitempty"`
	Kind        string    `json:"kind,omitempty"` // "android" | "desktop" | "browser" | "pc"
	LastIP      string    `json:"lastIp,omitempty"`
	LastChannel int       `json:"lastChannel"`
	LastTrimMS  int       `json:"lastTrimMs,omitempty"`
	LastSeenAt  time.Time `json:"lastSeenAt"`
}

// DisplayName returns the user-assigned alias, reported device name, or a
// readable fallback label.
func (d SavedDevice) DisplayName() string {
	if a := strings.TrimSpace(d.Alias); a != "" {
		return a
	}
	if d.ID == PCDeviceID {
		return "PC (Speaker Utama)"
	}
	if n := strings.TrimSpace(d.Name); n != "" && !strings.EqualFold(n, "localhost") {
		return n
	}
	if d.LastIP != "" {
		return "Speaker " + d.LastIP
	}
	return "Speaker"
}

// Validate checks bounds and required identifier format.
func (d SavedDevice) Validate() error {
	id := strings.TrimSpace(d.ID)
	if id != PCDeviceID && (len(id) < minInstallIDLen || len(id) > maxIDLen) {
		return fmt.Errorf("%w: id perangkat tidak valid", ErrInvalidDevice)
	}
	if d.LastChannel < 0 || d.LastChannel > 3 {
		return fmt.Errorf("%w: kanal %d di luar rentang [0..3]", ErrInvalidDevice, d.LastChannel)
	}
	minTrim := -10
	if id == PCDeviceID {
		minTrim = -80
	}
	if d.LastTrimMS < minTrim || d.LastTrimMS > 350 {
		return fmt.Errorf("%w: trim %d di luar rentang [%d..350]", ErrInvalidDevice, d.LastTrimMS, minTrim)
	}
	if len(d.Name) > maxNameLen || len(d.Alias) > maxNameLen {
		return fmt.Errorf("%w: nama/alias melebihi %d byte", ErrInvalidDevice, maxNameLen)
	}
	switch d.Kind {
	case "", "android", "desktop", "browser", "pc":
	default:
		return fmt.Errorf("%w: jenis perangkat %q tidak dikenal", ErrInvalidDevice, d.Kind)
	}
	return nil
}

// Store holds remembered device preferences persisted in devices.json.
type Store struct {
	Devices []SavedDevice `json:"devices"`
}

// DefaultStorePath returns the per-user config path for devices.json.
func DefaultStorePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Soryvu", "devices.json"), nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".soryvu-dev-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}
	if _, err := f.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func truncateUTF8(s string, maxBytes int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxBytes {
		return s
	}
	r := []rune(s)
	for len(string(r)) > maxBytes && len(r) > 0 {
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r))
}

// LoadSafe loads devices.json, backing up corrupt JSON to ".corrupt-<timestamp>"
// and skipping invalid individual entries with a warning.
func LoadSafe(path string) (*Store, string) {
	if path == "" {
		return &Store{}, ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Store{}, ""
		}
		return &Store{}, "Daftar perangkat tersimpan gagal dibaca: " + err.Error()
	}
	var raw Store
	if err := json.Unmarshal(data, &raw); err != nil {
		backup := fmt.Sprintf("%s.corrupt-%s", path, time.Now().Format("20060102-150405"))
		_ = writeFileAtomic(backup, data)
		return &Store{}, "File perangkat korup; cadangan dibuat di " + filepath.Base(backup)
	}
	valid := make([]SavedDevice, 0, len(raw.Devices))
	seen := make(map[string]bool, len(raw.Devices))
	skipped := 0
	for _, d := range raw.Devices {
		if err := d.Validate(); err != nil || seen[d.ID] {
			skipped++
			continue
		}
		seen[d.ID] = true
		valid = append(valid, d)
	}
	s := &Store{Devices: valid}
	s.enforceCap()
	if skipped > 0 {
		return s, fmt.Sprintf("%d entri perangkat tidak valid dilewati.", skipped)
	}
	return s, ""
}

// Save writes the device store atomically (fsync + 0600 + rename).
func (s *Store) Save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data)
}

func (s *Store) enforceCap() {
	if len(s.Devices) <= MaxDevices {
		return
	}
	sort.SliceStable(s.Devices, func(i, j int) bool {
		if s.Devices[i].ID == PCDeviceID {
			return true
		}
		if s.Devices[j].ID == PCDeviceID {
			return false
		}
		return s.Devices[i].LastSeenAt.After(s.Devices[j].LastSeenAt)
	})
	s.Devices = s.Devices[:MaxDevices]
}

// Get returns a copy of the saved device with id.
func (s *Store) Get(id string) (SavedDevice, bool) {
	id = strings.TrimSpace(id)
	for _, d := range s.Devices {
		if d.ID == id {
			return d, true
		}
	}
	return SavedDevice{}, false
}

// Upsert inserts or updates a device record, preserving any existing Alias,
// LastChannel, or Kind when omitted by the caller.
func (s *Store) Upsert(d SavedDevice) (SavedDevice, error) {
	d.ID = strings.TrimSpace(d.ID)
	d.Name = truncateUTF8(d.Name, maxNameLen)
	d.Alias = truncateUTF8(d.Alias, maxNameLen)
	d.LastChannel &= 3
	if d.LastSeenAt.IsZero() {
		d.LastSeenAt = time.Now()
	}
	if err := d.Validate(); err != nil {
		return SavedDevice{}, err
	}
	for i, cur := range s.Devices {
		if cur.ID == d.ID {
			if d.Alias == "" {
				d.Alias = cur.Alias
			}
			if d.Name == "" {
				d.Name = cur.Name
			}
			if d.Kind == "" {
				d.Kind = cur.Kind
			}
			if d.LastIP == "" {
				d.LastIP = cur.LastIP
			}
			s.Devices[i] = d
			return d, nil
		}
	}
	s.Devices = append(s.Devices, d)
	s.enforceCap()
	return d, nil
}

// SetChannel updates only LastChannel (and LastSeenAt) for id.
func (s *Store) SetChannel(id string, ch int) bool {
	id = strings.TrimSpace(id)
	ch &= 3
	for i := range s.Devices {
		if s.Devices[i].ID == id {
			s.Devices[i].LastChannel = ch
			s.Devices[i].LastSeenAt = time.Now()
			return true
		}
	}
	return false
}

// SetAlias updates only the custom display alias for id.
func (s *Store) SetAlias(id, alias string) bool {
	id = strings.TrimSpace(id)
	alias = truncateUTF8(alias, maxNameLen)
	for i := range s.Devices {
		if s.Devices[i].ID == id {
			s.Devices[i].Alias = alias
			return true
		}
	}
	return false
}

// Delete removes the saved device with id.
func (s *Store) Delete(id string) bool {
	id = strings.TrimSpace(id)
	for i, d := range s.Devices {
		if d.ID == id {
			s.Devices = append(s.Devices[:i], s.Devices[i+1:]...)
			return true
		}
	}
	return false
}
