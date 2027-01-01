package calibrate

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProfileStoreRoundTripAndMatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calibration.json")
	store, err := LoadProfiles(path)
	if err != nil {
		t.Fatal(err)
	}
	p := store.Upsert(Profile{
		PCOutputID:   "win-xfw-m18",
		PCOutputName: "XFW-M18",
		Mode:         "shared",
		SampleRate:   Rate,
		TrimsMS:      map[string]int{"PC": -80, "id-i2216": 148, "id-redmi": 131},
		DeviceNames:  map[string]string{"PC": "XFW-M18", "id-i2216": "I2216", "id-redmi": "Redmi Note 5"},
		VerifiedAt:   time.Now(),
		NeedsConfirm: true,
	})
	if err := store.Save(path); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadProfiles(path)
	if err != nil {
		t.Fatal(err)
	}
	// Peer ordering must not matter.
	got, ok := loaded.Match("win-xfw-m18", "shared", Rate, []string{"id-redmi", "id-i2216"})
	if !ok || got.ID != p.ID || got.TrimsMS["id-i2216"] != 148 {
		t.Fatalf("unexpected match: ok=%v profile=%+v", ok, got)
	}
	// Different PC output ID or missing peer must not match.
	if _, ok := loaded.Match("other-output", "shared", Rate, []string{"id-i2216", "id-redmi"}); ok {
		t.Fatal("must not match wrong PC output ID")
	}
	if _, ok := loaded.Match("", "shared", Rate, []string{"id-i2216", "id-redmi"}); ok {
		t.Fatal("must not match empty PC output ID")
	}
	if _, ok := loaded.Match("win-xfw-m18", "shared", Rate, []string{"id-i2216"}); ok {
		t.Fatal("must not match partial peer list")
	}

	// Delete works cleanly.
	if !loaded.Delete(p.ID) || len(loaded.Profiles) != 0 {
		t.Fatal("delete failed")
	}
}

func TestExportImportAndValidation(t *testing.T) {
	dir := t.TempDir()
	exportPath := filepath.Join(dir, "report.json")
	prof := Profile{
		ID:           "p1",
		PCOutputID:   "win-xfw-m18",
		PCOutputName: "XFW-M18",
		Mode:         "shared",
		SampleRate:   Rate,
		TrimsMS:      map[string]int{"PC": -50, "id-i2216": 178, "id-redmi": 169},
		DeviceNames:  map[string]string{"PC": "XFW-M18", "id-i2216": "I2216", "id-redmi": "Redmi Note 5"},
		LastErrorMS:  map[string]float64{"PC": 0, "id-i2216": 0.55, "id-redmi": 1.17},
		VerifiedAt:   time.Now(),
		NeedsConfirm: true,
	}
	if err := ExportFile(exportPath, ExportedCalibration{
		Profile:            prof,
		BaselineMS:         map[string]float64{"PC": 0, "id-i2216": -228, "id-redmi": -219},
		VerifiedMS:         map[string]float64{"PC": 0, "id-i2216": 0.55, "id-redmi": 1.17},
		EffectiveLatencyMS: 338,
		LipSyncWarning:     true,
	}); err != nil {
		t.Fatalf("ExportFile failed: %v", err)
	}

	imported, err := ImportProfile(exportPath)
	if err != nil {
		t.Fatalf("ImportProfile failed: %v", err)
	}
	if imported.PCOutputID != prof.PCOutputID || imported.TrimsMS["id-i2216"] != 178 || imported.LastErrorMS["id-redmi"] != 1.17 {
		t.Fatalf("unexpected imported profile: %+v", imported)
	}

	// Reject invalid trim bounds & missing PC output ID.
	badTrim := prof
	badTrim.TrimsMS = map[string]int{"id-i2216": 500}
	if err := ExportFile(filepath.Join(dir, "bad.json"), ExportedCalibration{Profile: badTrim}); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected ErrInvalidProfile for out-of-range trim, got %v", err)
	}
	badOutput := prof
	badOutput.PCOutputID = ""
	if err := badOutput.Validate(); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected ErrInvalidProfile for empty pcOutputId, got %v", err)
	}

	// Reject corrupt JSON on import.
	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportProfile(corrupt); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected ErrInvalidProfile for corrupt json, got %v", err)
	}
}

func TestLastProfileMultiProfileAndCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calibration.json")
	store := &ProfileStore{}

	p1 := store.SaveNamed(Profile{
		Name:         "Musik",
		PCOutputID:   "win-xfw-m18",
		PCOutputName: "XFW-M18",
		SampleRate:   Rate,
		TrimsMS:      map[string]int{"PC": -50, "id-1": 140},
		VerifiedAt:   time.Now(),
	})
	p2 := store.SaveNamed(Profile{
		Name:         "Meja Kerja",
		PCOutputID:   "win-xfw-m18",
		PCOutputName: "XFW-M18",
		SampleRate:   Rate,
		TrimsMS:      map[string]int{"PC": -20, "id-1": 110},
		VerifiedAt:   time.Now(),
	})
	if len(store.Profiles) != 2 || store.LastProfileID != p2.ID {
		t.Fatalf("expected 2 named profiles with last=%s, got len=%d last=%s", p2.ID, len(store.Profiles), store.LastProfileID)
	}
	if err := store.Save(path); err != nil {
		t.Fatal(err)
	}

	// Reload and confirm Match prefers LastProfileID when both match same hardware.
	loaded, warn := LoadProfilesSafe(path)
	if warn != "" {
		t.Fatalf("unexpected warning: %s", warn)
	}
	if matched, ok := loaded.Match("win-xfw-m18", "shared", Rate, []string{"id-1"}); !ok || matched.ID != p2.ID {
		t.Fatalf("expected Match to prefer LastProfileID %s, got %+v", p2.ID, matched)
	}
	// Switching LastProfileID switches match result.
	if !loaded.SetLastProfile(p1.ID) {
		t.Fatal("SetLastProfile failed")
	}
	if matched, ok := loaded.Match("win-xfw-m18", "shared", Rate, []string{"id-1"}); !ok || matched.ID != p1.ID {
		t.Fatalf("expected Match to prefer switched profile %s, got %+v", p1.ID, matched)
	}

	// Multi-profile import preserves all entries.
	imported, err := ImportProfiles(path)
	if err != nil || len(imported) != 2 {
		t.Fatalf("expected 2 imported profiles, got %d err=%v", len(imported), err)
	}

	// Deleting last profile falls back cleanly to remaining profile.
	if !loaded.Delete(p1.ID) || loaded.LastProfileID != p2.ID {
		t.Fatalf("expected fallback LastProfileID=%s after delete, got %s", p2.ID, loaded.LastProfileID)
	}

	// Corrupt JSON is backed up and falls back to empty store safely.
	corruptPath := filepath.Join(dir, "corrupt-store.json")
	if err := os.WriteFile(corruptPath, []byte("{bad-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	recovered, warn := LoadProfilesSafe(corruptPath)
	if recovered == nil || len(recovered.Profiles) != 0 || warn == "" {
		t.Fatalf("expected empty recovered store + warning, got len=%d warn=%q", len(recovered.Profiles), warn)
	}
	matches, _ := filepath.Glob(corruptPath + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("expected corrupt backup file, got %v", matches)
	}

	// Invalid entry inside valid JSON is skipped with warning.
	mixedPath := filepath.Join(dir, "mixed.json")
	mixed := `{"lastProfileId":"bad","profiles":[{"id":"bad","pcOutputId":"","sampleRate":48000,"trimsMs":{"PC":0}},{"id":"good","name":"Valid","pcOutputId":"pc1","sampleRate":48000,"trimsMs":{"PC":0,"d1":50}}]}`
	if err := os.WriteFile(mixedPath, []byte(mixed), 0o600); err != nil {
		t.Fatal(err)
	}
	mixedStore, warn := LoadProfilesSafe(mixedPath)
	if len(mixedStore.Profiles) != 1 || mixedStore.LastProfileID != "good" || warn == "" {
		t.Fatalf("expected 1 valid profile with fallback last='good' + warning, got %+v warn=%q", mixedStore, warn)
	}
}
