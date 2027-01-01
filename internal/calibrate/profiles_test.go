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
