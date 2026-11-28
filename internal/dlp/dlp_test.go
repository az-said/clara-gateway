package dlp

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type goldenCase struct {
	Name       string `json:"name"`
	Input      string `json:"input"`
	Normalized string `json:"normalized"`
	DigestHex  string `json:"digest_hex"`
}

type goldenFile struct {
	Key   string       `json:"key"`
	Cases []goldenCase `json:"cases"`
}

func testdata(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", "golden", name)
}

func TestGoldenNormalizeAndDigest(t *testing.T) {
	b, err := os.ReadFile(testdata("dlp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var g goldenFile
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	key := []byte(g.Key)
	for _, c := range g.Cases {
		if got := NormalizeV1(c.Input); got != c.Normalized {
			t.Errorf("%s: normalize %q → %q, want %q", c.Name, c.Input, got, c.Normalized)
		}
		got := hex.EncodeToString(Digest(key, c.Input))
		if got != c.DigestHex {
			t.Errorf("%s: digest %q → %s, want %s", c.Name, c.Input, got, c.DigestHex)
		}
	}
}

func TestScanFindsNormalizedVariant(t *testing.T) {
	key := []byte("task-key-for-golden")
	// Ticket form does not NFKC-collapse onto "Alice Chen"; the tap is
	// given every variant's digest (ADR 0015).
	ds := [][]byte{Digest(key, "Alice Chen"), Digest(key, "CHEN/ALICE")}
	hits := Scan([]byte(`{"t":"CHEN/ALICE"}`), key, ds)
	if len(hits) == 0 {
		t.Fatal("expected a hit on the ticket-form rendering")
	}
	if hits := Scan([]byte(`{"t":"Dana Cohen"}`), key, ds); len(hits) != 0 {
		t.Fatal("surrogate must not hit a real-value digest")
	}
}
