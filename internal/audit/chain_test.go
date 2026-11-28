package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashChainVerifiesAndDetectsTamper(t *testing.T) {
	l := New()
	l.Append("task.created", "clara-router", nil, map[string]string{"provider": "openmuse"})
	l.Append("dlp.ok", "clara-router", nil, map[string]string{"bytes": "12"})
	if err := l.Verify(); err != nil {
		t.Fatal(err)
	}
	l.items[1].Kind = "tampered"
	if err := l.Verify(); err == nil {
		t.Fatal("expected tamper to fail")
	}
}

func TestExportJSONL(t *testing.T) {
	l := New()
	l.Append("task.created", "clara-router", nil, map[string]string{"provider": "openai"})
	b, err := l.Export("")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || b[len(b)-1] != '\n' {
		t.Fatalf("%q", b)
	}
}

func TestPersistJSONL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	t.Setenv("CLARA_AUDIT_PATH", path)
	l := New()
	l.Append("task.created", "clara-router", nil, map[string]string{"provider": "mock"})
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"kind":"task.created"`) {
		t.Fatalf("%s", raw)
	}
}
