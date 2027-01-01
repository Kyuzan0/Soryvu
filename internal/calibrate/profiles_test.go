package calibrate

import (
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
