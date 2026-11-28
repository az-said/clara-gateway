// Package dlp is the Go hot-path mirror of engines/mask DLP (ADR 0015).
// Normalization v1 and HMAC-SHA256 digests must match the Rust crate
// byte-for-byte; testdata/golden/dlp.json pins both.
package dlp

import (
	"crypto/hmac"
	"crypto/sha256"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizationVersion is VariantDigestSet.normalization_version.
const NormalizationVersion = 1

// NormalizeV1: lowercase, keep letters and digits, fold fullwidth ASCII
// (U+FF01–U+FF5E) to ASCII. Rust applies NFKC first; for Clara's Latin/digit
// PII this is equivalent and avoids a newer x/text requirement.
func NormalizeV1(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0xFF01 && r <= 0xFF5E {
			r = r - 0xFF01 + '!'
		}
		for _, c := range strings.ToLower(string(r)) {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				b.WriteRune(c)
			}
		}
	}
	return b.String()
}

// Digest is HMAC-SHA256(key, normalize_v1(variant) || 0x1f) matching
// engines/mask::rng::hmac with a single part.
func Digest(key []byte, variant string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(NormalizeV1(variant)))
	mac.Write([]byte{0x1f})
	return mac.Sum(nil)
}

// Hit is one digest match in a payload.
type Hit struct {
	Start     int
	End       int
	DigestHex string
}

// Scan proposes 1–3 token windows over the payload (and a percent-decoded
// view) and reports digest membership.
func Scan(payload []byte, key []byte, digestSet [][]byte) []Hit {
	set := map[string]struct{}{}
	for _, d := range digestSet {
		set[string(d)] = struct{}{}
	}
	text := string(payload)
	var hits []Hit
	seen := map[int]bool{}
	consider := func(start, end int, raw string) {
		if raw == "" || seen[start] {
			return
		}
		d := Digest(key, raw)
		if _, ok := set[string(d)]; ok {
			seen[start] = true
			hits = append(hits, Hit{Start: start, End: end, DigestHex: hexEncode(d)})
		}
	}
	for _, view := range []string{text, percentDecode(text)} {
		propose(view, consider)
	}
	return hits
}

func hexEncode(b []byte) string {
	const h = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2], out[i*2+1] = h[v>>4], h[v&0x0f]
	}
	return string(out)
}

func percentDecode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '%' && i+2 < len(s) {
			hi, ok1 := unhex(s[i+1])
			lo, ok2 := unhex(s[i+2])
			if ok1 && ok2 {
				b.WriteByte(hi<<4 | lo)
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	if !utf8.ValidString(b.String()) {
		return s
	}
	return b.String()
}

func unhex(x byte) (byte, bool) {
	switch {
	case x >= '0' && x <= '9':
		return x - '0', true
	case x >= 'a' && x <= 'f':
		return x - 'a' + 10, true
	case x >= 'A' && x <= 'F':
		return x - 'A' + 10, true
	}
	return 0, false
}

func propose(text string, consider func(int, int, string)) {
	consider(0, len(text), text)
	type tok struct{ s, e int }
	var toks []tok
	start := -1
	for i, r := range text {
		if unicode.IsSpace(r) {
			if start >= 0 {
				toks = append(toks, tok{start, i})
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		toks = append(toks, tok{start, len(text)})
	}
	for i := range toks {
		for n := 1; n <= 3 && i+n <= len(toks); n++ {
			s, e := toks[i].s, toks[i+n-1].e
			consider(s, e, text[s:e])
		}
	}
	// Quoted / slash-joined compounds: "CHEN/ALICE", alice.chen@x.com
	start = -1
	for i, r := range text {
		ok := unicode.IsLetter(r) || unicode.IsDigit(r) || r == '/' || r == '.' || r == '@' || r == '-' || r == '_'
		if ok && start < 0 {
			start = i
		}
		if !ok && start >= 0 {
			consider(start, i, text[start:i])
			start = -1
		}
	}
	if start >= 0 {
		consider(start, len(text), text[start:])
	}
}
