package calibrate

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	// ExportSchema identifies Soryvu's standalone calibration result JSON format.
	ExportSchema  = "soryvu-calibration-v1"
	maxImportSize = 1 << 20 // 1 MiB
)

var ErrInvalidProfile = errors.New("format profil kalibrasi tidak valid")

// Profile stores a verified calibration result bound to the PC output ID and
// paired peer installation IDs (never matched by IP address or name alone).
type Profile struct {
	ID           string             `json:"id"`
	PCOutputID   string             `json:"pcOutputId"`
	PCOutputName string             `json:"pcOutputName"`
	Mode         string             `json:"mode"`
	SampleRate   int                `json:"sampleRate"`
	TrimsMS      map[string]int     `json:"trimsMs"`
	Channels     map[string]int     `json:"channels,omitempty"`
	DeviceNames  map[string]string  `json:"deviceNames,omitempty"`
	RouteIDs     map[string]string  `json:"routeIds,omitempty"`
	LastErrorMS  map[string]float64 `json:"lastErrorMs,omitempty"`
	VerifiedAt   time.Time          `json:"verifiedAt"`
	NeedsConfirm bool               `json:"needsConfirm,omitempty"`
}

// Validate checks that a profile has safe bounds and required identifiers.
func (p Profile) Validate() error {
	if p.PCOutputID == "" {
		return fmt.Errorf("%w: pcOutputId kosong", ErrInvalidProfile)
	}
	if p.SampleRate < 8000 || p.SampleRate > 192000 {
		return fmt.Errorf("%w: sampleRate %d tidak valid", ErrInvalidProfile, p.SampleRate)
	}
	if len(p.TrimsMS) == 0 {
		return fmt.Errorf("%w: daftar trimsMs kosong", ErrInvalidProfile)
	}
	for id, trim := range p.TrimsMS {
		minTrim := -10
		if id == DefaultPCID {
			minTrim = -80
		}
		if trim < minTrim || trim > 350 {
			return fmt.Errorf("%w: trim %s = %d ms di luar rentang [%d..350]", ErrInvalidProfile, id, trim, minTrim)
		}
	}
	return nil
}

// ExportedCalibration is the standalone JSON report written when the user
// explicitly exports a calibration result to disk.
type ExportedCalibration struct {
	Schema             string             `json:"schema"`
	SavedAt            time.Time          `json:"savedAt"`
	Profile            Profile            `json:"profile"`
	BaselineMS         map[string]float64 `json:"baselineMs,omitempty"`
	VerifiedMS         map[string]float64 `json:"verifiedMs,omitempty"`
	EffectiveLatencyMS int                `json:"effectiveLatencyMs"`
	LipSyncWarning     bool               `json:"lipSyncWarning"`
	ManualOnly         []string           `json:"manualOnly,omitempty"`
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

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".soryvu-cal-*.tmp")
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

// Save writes the profile store atomically and durably (fsync + rename).
func (s *ProfileStore) Save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data)
}

// ExportFile writes a standalone validated calibration report JSON to path.
func ExportFile(path string, exp ExportedCalibration) error {
	if exp.Schema == "" {
		exp.Schema = ExportSchema
	}
	if exp.SavedAt.IsZero() {
		exp.SavedAt = time.Now()
	}
	if err := exp.Profile.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(exp, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data)
}

// ImportProfile reads and validates a profile from an exported report JSON,
// a single Profile JSON, or a ProfileStore JSON file.
func ImportProfile(path string) (Profile, error) {
	f, err := os.Open(path)
	if err != nil {
		return Profile{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImportSize+1))
	if err != nil {
		return Profile{}, err
	}
	if len(data) > maxImportSize {
		return Profile{}, fmt.Errorf("%w: ukuran file melebihi 1 MB", ErrInvalidProfile)
	}
	var exp ExportedCalibration
	if err := json.Unmarshal(data, &exp); err == nil && exp.Schema == ExportSchema {
		if err := exp.Profile.Validate(); err != nil {
			return Profile{}, err
		}
		return exp.Profile, nil
	}
	var store ProfileStore
	if err := json.Unmarshal(data, &store); err == nil && len(store.Profiles) > 0 {
		if err := store.Profiles[0].Validate(); err != nil {
			return Profile{}, err
		}
		return store.Profiles[0], nil
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return Profile{}, fmt.Errorf("%w: %v", ErrInvalidProfile, err)
	}
	if err := p.Validate(); err != nil {
		return Profile{}, err
	}
	return p, nil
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
