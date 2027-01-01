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
	Name         string             `json:"name,omitempty"`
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
	UpdatedAt    time.Time          `json:"updatedAt,omitempty"`
	NeedsConfirm bool               `json:"needsConfirm,omitempty"`
}

// DisplayName returns the user-assigned profile name or a readable fallback.
func (p Profile) DisplayName() string {
	if p.Name != "" {
		return p.Name
	}
	base := p.PCOutputName
	if base == "" {
		base = "Profil"
	}
	peers := len(p.TrimsMS)
	if _, hasPC := p.TrimsMS[DefaultPCID]; hasPC && peers > 0 {
		peers--
	}
	if peers > 0 {
		return fmt.Sprintf("%s · %d speaker", base, peers)
	}
	return base
}

// Validate checks that a profile has safe bounds and required identifiers.
func (p Profile) Validate() error {
	for _, ch := range p.Channels {
		if ch < 0 || ch > 3 {
			return fmt.Errorf("%w: kanal speaker di luar rentang 0..3", ErrInvalidProfile)
		}
	}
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
	LastProfileID string    `json:"lastProfileId,omitempty"`
	Profiles      []Profile `json:"profiles"`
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
	s.normalize()
	return &s, nil
}

// LoadProfilesSafe loads profiles with safe corruption recovery: if the JSON is
// unreadable or corrupt, it backs up the original file beside path with a
// ".corrupt-<timestamp>" suffix and returns an empty store plus a warning.
// Invalid individual entries are skipped with a warning.
func LoadProfilesSafe(path string) (*ProfileStore, string) {
	if path == "" {
		return &ProfileStore{}, ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ProfileStore{}, ""
		}
		return &ProfileStore{}, "Profil tersimpan gagal dibaca: " + err.Error()
	}
	var raw ProfileStore
	if err := json.Unmarshal(data, &raw); err != nil {
		backup := fmt.Sprintf("%s.corrupt-%s", path, time.Now().Format("20060102-150405"))
		_ = writeFileAtomic(backup, data)
		return &ProfileStore{}, "File profil korup; cadangan dibuat di " + filepath.Base(backup)
	}
	valid := make([]Profile, 0, len(raw.Profiles))
	skipped := 0
	for _, p := range raw.Profiles {
		if err := p.Validate(); err != nil {
			skipped++
			continue
		}
		valid = append(valid, p)
	}
	s := &ProfileStore{
		LastProfileID: raw.LastProfileID,
		Profiles:      valid,
	}
	s.normalize()
	if skipped > 0 {
		return s, fmt.Sprintf("%d profil tidak valid dilewati saat memuat.", skipped)
	}
	return s, ""
}

func (s *ProfileStore) normalize() {
	if len(s.Profiles) == 0 {
		s.LastProfileID = ""
		return
	}
	for i := range s.Profiles {
		if s.Profiles[i].ID == "" {
			s.Profiles[i].ID = NewProfileID()
		}
	}
	if _, ok := s.ByID(s.LastProfileID); !ok {
		s.LastProfileID = s.Profiles[0].ID
	}
}

// ByID returns a copy of the profile matching id.
func (s *ProfileStore) ByID(id string) (*Profile, bool) {
	if id == "" {
		return nil, false
	}
	for i := range s.Profiles {
		if s.Profiles[i].ID == id {
			cp := s.Profiles[i]
			return &cp, true
		}
	}
	return nil, false
}

// LastProfile returns the last-used profile (or the first available fallback).
func (s *ProfileStore) LastProfile() (*Profile, bool) {
	if p, ok := s.ByID(s.LastProfileID); ok {
		return p, true
	}
	if len(s.Profiles) > 0 {
		cp := s.Profiles[0]
		return &cp, true
	}
	return nil, false
}

// SetLastProfile updates LastProfileID if id exists in the store.
func (s *ProfileStore) SetLastProfile(id string) bool {
	if _, ok := s.ByID(id); !ok {
		return false
	}
	s.LastProfileID = id
	return true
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

// ImportProfiles reads and validates one or more profiles from an exported
// report JSON, a ProfileStore JSON, or a single Profile JSON file.
func ImportProfiles(path string) ([]Profile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImportSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImportSize {
		return nil, fmt.Errorf("%w: ukuran file melebihi 1 MB", ErrInvalidProfile)
	}
	var exp ExportedCalibration
	if err := json.Unmarshal(data, &exp); err == nil && exp.Schema == ExportSchema {
		if err := exp.Profile.Validate(); err != nil {
			return nil, err
		}
		return []Profile{exp.Profile}, nil
	}
	var store ProfileStore
	if err := json.Unmarshal(data, &store); err == nil && len(store.Profiles) > 0 {
		out := make([]Profile, 0, len(store.Profiles))
		for _, p := range store.Profiles {
			if err := p.Validate(); err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		return out, nil
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidProfile, err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return []Profile{p}, nil
}

// ImportProfile reads and validates the first profile from path.
func ImportProfile(path string) (Profile, error) {
	list, err := ImportProfiles(path)
	if err != nil {
		return Profile{}, err
	}
	return list[0], nil
}

// NewProfileID returns a random 12-byte hex identifier.
func NewProfileID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// SaveNamed inserts a new named profile when p.ID is empty, or updates the
// existing profile with matching ID (allowing multiple named profiles for the
// same hardware setup). It also records LastProfileID.
func (s *ProfileStore) SaveNamed(p Profile) Profile {
	if p.ID == "" {
		p.ID = NewProfileID()
	}
	if p.Mode == "" {
		p.Mode = "shared"
	}
	if p.SampleRate <= 0 {
		p.SampleRate = Rate
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now()
	}
	for i, existing := range s.Profiles {
		if existing.ID == p.ID {
			s.Profiles[i] = p
			s.LastProfileID = p.ID
			return p
		}
	}
	s.Profiles = append(s.Profiles, p)
	s.LastProfileID = p.ID
	return p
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
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now()
	}
	key := profileKey(p.PCOutputID, p.Mode, p.SampleRate, mapKeys(p.TrimsMS))
	for i, existing := range s.Profiles {
		if existing.ID == p.ID || profileKey(existing.PCOutputID, existing.Mode, existing.SampleRate, mapKeys(existing.TrimsMS)) == key {
			p.ID = existing.ID
			s.Profiles[i] = p
			s.LastProfileID = p.ID
			return p
		}
	}
	s.Profiles = append(s.Profiles, p)
	s.LastProfileID = p.ID
	return p
}

// Delete removes the profile with the given ID and reports whether it existed.
// If the deleted profile was LastProfileID, LastProfileID falls back cleanly.
func (s *ProfileStore) Delete(id string) bool {
	for i, p := range s.Profiles {
		if p.ID == id {
			s.Profiles = append(s.Profiles[:i], s.Profiles[i+1:]...)
			if s.LastProfileID == id {
				if len(s.Profiles) > 0 {
					s.LastProfileID = s.Profiles[0].ID
				} else {
					s.LastProfileID = ""
				}
			}
			return true
		}
	}
	return false
}

// Match finds a saved profile matching the exact PC output ID, mode, sample
// rate, and set of device IDs (PC + peer install IDs). When multiple profiles
// match, LastProfileID is preferred.
func (s *ProfileStore) Match(pcOutputID, mode string, rate int, peerIDs []string) (*Profile, bool) {
	if pcOutputID == "" || len(peerIDs) == 0 {
		return nil, false
	}
	wantDevices := append([]string{DefaultPCID}, peerIDs...)
	wantKey := profileKey(pcOutputID, mode, rate, wantDevices)
	var firstMatch *Profile
	for i := range s.Profiles {
		p := &s.Profiles[i]
		if profileKey(p.PCOutputID, p.Mode, p.SampleRate, mapKeys(p.TrimsMS)) == wantKey {
			if p.ID == s.LastProfileID {
				cp := *p
				return &cp, true
			}
			if firstMatch == nil {
				cp := *p
				firstMatch = &cp
			}
		}
	}
	if firstMatch != nil {
		return firstMatch, true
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
