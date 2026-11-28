// Package egresscap writes every agent-bound payload to CLARA_EGRESS_CAPTURE_DIR
// so the I1 canary gate can scan it (ADR 0017).
package egresscap

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

var seq atomic.Uint64

// Dir is CLARA_EGRESS_CAPTURE_DIR, or empty if unset.
func Dir() string {
	return os.Getenv("CLARA_EGRESS_CAPTURE_DIR")
}

var mu sync.Mutex

// Write stores one agent-facing payload. name should be a short surface
// label (read, snapshot, screenshot-html, session, download, mcp).
func Write(sessionID, name string, payload []byte) error {
	dir := Dir()
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	n := seq.Add(1)
	fn := fmt.Sprintf("%s-%s-%d-%d", sanitize(sessionID), sanitize(name), time.Now().UnixNano(), n)
	path := filepath.Join(dir, fn)
	mu.Lock()
	defer mu.Unlock()
	return os.WriteFile(path, payload, 0o644)
}

func sanitize(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b = append(b, c)
		} else {
			b = append(b, '-')
		}
	}
	if len(b) > 40 {
		b = b[:40]
	}
	if len(b) == 0 {
		return "x"
	}
	return string(b)
}
