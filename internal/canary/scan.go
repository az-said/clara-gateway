package canary

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Hit is one canary occurrence in scanned content.
type Hit struct {
	Path     string
	Line     int
	CanaryID string
	Type     Type
	Variant  string
	// How the match was found: "text", "collapsed" (whitespace-collapsed),
	// or "digits" (digit-only projection).
	Mode string
}

func (h Hit) String() string {
	return fmt.Sprintf("%s:%d: canary %s (%s) via %s match %q", h.Path, h.Line, h.CanaryID, h.Type, h.Mode, h.Variant)
}

// Scanner holds the precomputed variant list.
type Scanner struct {
	variants []Variant
	// lower-cased text variants for the text and collapsed modes
	texts []lowered
	// digit variants (>= 7 digits) for the digits mode
	digits []Variant
}

type lowered struct {
	v     Variant
	lower []byte
}

// NewScanner prepares a scanner for a canary set.
func NewScanner(s *Set) *Scanner {
	sc := &Scanner{variants: AllVariants(s)}
	for _, v := range sc.variants {
		if v.Text != "" {
			sc.texts = append(sc.texts, lowered{v: v, lower: bytes.ToLower([]byte(v.Text))})
		}
		if len(v.Digits) >= 7 {
			sc.digits = append(sc.digits, v)
		}
	}
	return sc
}

// ScanBytes scans one blob (text or binary) and returns every hit.
func (sc *Scanner) ScanBytes(path string, content []byte) []Hit {
	var hits []Hit
	seen := map[string]bool{}
	record := func(off int, v Variant, mode string) {
		line := 1 + bytes.Count(content[:off], []byte{'\n'})
		k := fmt.Sprintf("%d|%s|%s", line, v.CanaryID, v.Text)
		if seen[k] {
			return
		}
		seen[k] = true
		hits = append(hits, Hit{Path: path, Line: line, CanaryID: v.CanaryID, Type: v.Type, Variant: v.Text, Mode: mode})
	}

	// Mode 1: case-insensitive raw search. Covers UTF-8 text, HTML, JSON,
	// and plain-text strings embedded in binaries (PNG tEXt, PDF streams).
	lc := bytes.ToLower(content)
	for _, t := range sc.texts {
		for _, off := range allIndexes(lc, t.lower) {
			record(off, t.v, "text")
		}
	}

	// Mode 2: whitespace-collapsed (runs of whitespace and zero-width chars
	// become a single space, soft hyphens removed). Catches values split
	// across line breaks or padded with NBSPs.
	collapsed, back := collapse(lc)
	for _, t := range sc.texts {
		needle := collapseSimple(t.lower)
		for _, off := range allIndexes(collapsed, needle) {
			record(back[off], t.v, "collapsed")
		}
	}

	// Mode 3: digit-only projection. Catches PANs/phones regardless of
	// grouping ("4 5 3 9", "4539-8721", "4539 8721 ...").
	if len(sc.digits) > 0 {
		proj, dback := digitProjection(content)
		for _, v := range sc.digits {
			for _, off := range allIndexes(proj, []byte(v.Digits)) {
				record(dback[off], v, "digits")
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Line != hits[j].Line {
			return hits[i].Line < hits[j].Line
		}
		return hits[i].CanaryID < hits[j].CanaryID
	})
	return hits
}

// ScanPaths walks files and directories. `exclude` entries are matched as
// path prefixes (cleaned) or as base-name globs.
func (sc *Scanner) ScanPaths(paths []string, exclude []string) ([]Hit, int, error) {
	var hits []Hit
	files := 0
	ex := make([]string, len(exclude))
	for i, e := range exclude {
		ex[i] = filepath.Clean(e)
	}
	excluded := func(p string) bool {
		cp := filepath.Clean(p)
		base := filepath.Base(cp)
		for _, e := range ex {
			if cp == e || strings.HasPrefix(cp, e+string(filepath.Separator)) {
				return true
			}
			if ok, _ := filepath.Match(e, base); ok {
				return true
			}
		}
		return false
	}
	for _, root := range paths {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if excluded(p) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			files++
			hits = append(hits, sc.ScanBytes(p, b)...)
			return nil
		})
		if err != nil {
			return hits, files, err
		}
	}
	return hits, files, nil
}

func allIndexes(hay, needle []byte) []int {
	if len(needle) == 0 {
		return nil
	}
	var out []int
	start := 0
	for {
		i := bytes.Index(hay[start:], needle)
		if i < 0 {
			return out
		}
		out = append(out, start+i)
		start += i + 1
	}
}

// collapse returns the whitespace-collapsed form of b and a back-map from
// collapsed offsets to original offsets.
func collapse(b []byte) ([]byte, []int) {
	out := make([]byte, 0, len(b))
	back := make([]int, 0, len(b))
	prevSpace := false
	for i := 0; i < len(b); {
		r, size := decodeRune(b[i:])
		switch {
		case r == 0xAD || r == 0x200B || r == 0x200C || r == 0x200D || r == 0xFEFF: // soft hyphen, zero-width
		case unicode.IsSpace(r) || r == 0xA0:
			if !prevSpace {
				out = append(out, ' ')
				back = append(back, i)
				prevSpace = true
			}
		default:
			out = append(out, b[i:i+size]...)
			for j := 0; j < size; j++ {
				back = append(back, i)
			}
			prevSpace = false
		}
		i += size
	}
	return out, back
}

func collapseSimple(b []byte) []byte {
	c, _ := collapse(b)
	return c
}

func digitProjection(b []byte) ([]byte, []int) {
	out := make([]byte, 0, len(b)/2)
	back := make([]int, 0, len(b)/2)
	for i, c := range b {
		if c >= '0' && c <= '9' {
			out = append(out, c)
			back = append(back, i)
		}
	}
	return out, back
}

func decodeRune(b []byte) (rune, int) {
	r, size := utf8.DecodeRune(b)
	if r == utf8.RuneError && size <= 1 {
		// Invalid byte (binary content): treat as an opaque single byte.
		return rune(b[0]) | 0x100000, 1
	}
	return r, size
}
