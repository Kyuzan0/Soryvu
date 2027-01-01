package calibrate

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Profile stores a verified calibration result bound to the PC output ID and
// paired peer installation IDs (never matched by IP address or name alone).
type Profile struct {
	ID           string             `json:"id"`
	PCOutputID   string             `json:"pcOutputId"`
	PCOutputName string             `json:"pcOutputName"`
	Mode         string             `json:"mode"`
	SampleRate   int                `json:"sampleRate"`
	TrimsMS      map[string]int     `json:"trimsMs"`
	DeviceNames  map[string]string  `json:"deviceNames,omitempty"`
	RouteIDs     map[string]string  `json:"routeIds,omitempty"`
	LastErrorMS  map[string]float64 `json:"lastErrorMs,omitempty"`
	VerifiedAt   time.Time          `json:"verifiedAt"`
	NeedsConfirm bool               `json:"needsConfirm,omitempty"`
}

// ProfileStore persists calibration profiles locally in JSON.
type ProfileStore struct {
	Profiles []Profile `json:"profiles"`
}

// DefaultProfilePath returns the per-user config path for calibration profiles.
func DefaultProfilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Soryvu", "calibration.json"), nil
}

// LoadProfiles reads profiles from path, returning an empty store if missing.
func LoadProfiles(path string) (*ProfileStore, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ProfileStore{}, nil
		}
		return nil, err
	}
	var s ProfileStore
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Save writes the profile store atomically with private file permissions.
func (s *ProfileStore) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// NewProfileID returns a random 12-byte hex identifier.
func NewProfileID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Upsert replaces an existing profile with the same ID or output/peer key.
func (s *ProfileStore) Upsert(p Profile) Profile {
	if p.ID == "" {
		p.ID = NewProfileID()
	}
	if p.Mode == "" {
		p.Mode = "shared"
	}
	if p.SampleRate <= 0 {
		p.SampleRate = Rate
	}
	key := profileKey(p.PCOutputID, p.Mode, p.SampleRate, mapKeys(p.TrimsMS))
	for i, existing := range s.Profiles {
		if existing.ID == p.ID || profileKey(existing.PCOutputID, existing.Mode, existing.SampleRate, mapKeys(existing.TrimsMS)) == key {
			p.ID = existing.ID
			s.Profiles[i] = p
			return p
		}
	}
	s.Profiles = append(s.Profiles, p)
	return p
}

// Delete removes the profile with the given ID and reports whether it existed.
func (s *ProfileStore) Delete(id string) bool {
	for i, p := range s.Profiles {
		if p.ID == id {
			s.Profiles = append(s.Profiles[:i], s.Profiles[i+1:]...)
			return true
		}
	}
	return false
}

// Match finds a saved profile matching the exact PC output ID, mode, sample
// rate, and set of device IDs (PC + peer install IDs). It refuses empty
// PCOutputID or empty peerIDs to prevent accidental cross-device reuse.
func (s *ProfileStore) Match(pcOutputID, mode string, rate int, peerIDs []string) (*Profile, bool) {
	if pcOutputID == "" || len(peerIDs) == 0 {
		return nil, false
	}
	wantDevices := append([]string{DefaultPCID}, peerIDs...)
	wantKey := profileKey(pcOutputID, mode, rate, wantDevices)
	for i := range s.Profiles {
		p := &s.Profiles[i]
		if profileKey(p.PCOutputID, p.Mode, p.SampleRate, mapKeys(p.TrimsMS)) == wantKey {
			cp := *p
			return &cp, true
		}
	}
	return nil, false
}

func mapKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func profileKey(pcOutputID, mode string, rate int, devices []string) string {
	d := append([]string(nil), devices...)
	sort.Strings(d)
	b, _ := json.Marshal([]any{pcOutputID, mode, rate, d})
	return string(b)
}
