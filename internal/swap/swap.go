// Package swap applies vault mapping tables in both directions (spec §6.2).
// Longest match wins; replacement preserves the matched span's case style.
package swap

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
)

// Direction of substitution.
type Direction int

const (
	Tokenize   Direction = iota // real variants → surrogate counterparts
	Detokenize                  // surrogate variants → real counterparts
)

type pair struct {
	from string
	to   string
}

// Replace substitutes every mapping variant in text. Secrets (password, OTP,
// CVV, API secret, security answer) are never surrogated: outbound they
// become [REDACTED:TYPE] if the real still appears; inbound they are not
// written from agent text (the caller must intercept).
func Replace(text string, entries []*commonv1.MappingEntry, dir Direction) string {
	if text == "" || len(entries) == 0 {
		return text
	}
	var pairs []pair
	for _, e := range entries {
		if e == nil {
			continue
		}
		if isSecret(e.Type) {
			if dir == Tokenize {
				for _, v := range e.RealVariants {
					if v != "" {
						pairs = append(pairs, pair{from: v, to: redacted(e.Type)})
					}
				}
				if e.RealCanonical != "" {
					pairs = append(pairs, pair{from: e.RealCanonical, to: redacted(e.Type)})
				}
			}
			continue
		}
		src, dst := e.RealVariants, e.SurrogateVariants
		srcC, dstC := e.RealCanonical, e.SurrogateCanonical
		if dir == Detokenize {
			src, dst = e.SurrogateVariants, e.RealVariants
			srcC, dstC = e.SurrogateCanonical, e.RealCanonical
		}
		n := len(src)
		if len(dst) < n {
			n = len(dst)
		}
		for i := 0; i < n; i++ {
			if src[i] == "" || dst[i] == "" {
				continue
			}
			pairs = append(pairs, pair{from: src[i], to: dst[i]})
		}
		if srcC != "" && dstC != "" {
			pairs = append(pairs, pair{from: srcC, to: dstC})
		}
	}
	if len(pairs) == 0 {
		return text
	}
	sort.Slice(pairs, func(i, j int) bool {
		return len(pairs[i].from) > len(pairs[j].from)
	})

	lower := strings.ToLower(text)
	type hit struct {
		start, end int
		to         string
		from       string
	}
	var hits []hit
	used := make([]bool, len(text))
	for _, p := range pairs {
		needle := strings.ToLower(p.from)
		if needle == "" {
			continue
		}
		from := 0
		for {
			i := strings.Index(lower[from:], needle)
			if i < 0 {
				break
			}
			i += from
			j := i + len(needle)
			if overlap(used, i, j) {
				from = i + 1
				continue
			}
			for k := i; k < j && k < len(used); k++ {
				used[k] = true
			}
			matched := text[i:j]
			repl := p.to
			if !strings.HasPrefix(p.to, "[REDACTED:") {
				repl = applyCase(matched, p.to)
			}
			hits = append(hits, hit{start: i, end: j, to: repl, from: p.from})
			from = j
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].start < hits[j].start })
	var b strings.Builder
	last := 0
	for _, h := range hits {
		if h.start < last {
			continue
		}
		b.WriteString(text[last:h.start])
		b.WriteString(h.to)
		last = h.end
	}
	b.WriteString(text[last:])
	return b.String()
}

func overlap(used []bool, i, j int) bool {
	if i < 0 {
		return true
	}
	if j > len(used) {
		j = len(used)
	}
	for k := i; k < j; k++ {
		if used[k] {
			return true
		}
	}
	return false
}

func applyCase(matched, replacement string) string {
	if matched == "" || replacement == "" {
		return replacement
	}
	upper, lower, letters := true, true, false
	for _, r := range matched {
		if unicode.IsLetter(r) {
			letters = true
			if !unicode.IsUpper(r) {
				upper = false
			}
			if !unicode.IsLower(r) {
				lower = false
			}
		}
	}
	switch {
	case letters && upper:
		return strings.ToUpper(replacement)
	case letters && lower:
		return strings.ToLower(replacement)
	default:
		return replacement
	}
}

func isSecret(t commonv1.PiiType) bool {
	switch t {
	case commonv1.PiiType_PII_TYPE_CREDENTIAL_PASSWORD,
		commonv1.PiiType_PII_TYPE_ONE_TIME_CODE,
		commonv1.PiiType_PII_TYPE_CARD_CVV,
		commonv1.PiiType_PII_TYPE_API_SECRET,
		commonv1.PiiType_PII_TYPE_SECURITY_ANSWER:
		return true
	}
	return false
}

func redacted(t commonv1.PiiType) string {
	name := strings.TrimPrefix(t.String(), "PII_TYPE_")
	return "[REDACTED:" + name + "]"
}

// ContainsReal reports whether any real variant still appears in text.
func ContainsReal(text string, entries []*commonv1.MappingEntry) bool {
	if text == "" {
		return false
	}
	lower := strings.ToLower(text)
	for _, e := range entries {
		if e == nil {
			continue
		}
		for _, v := range e.RealVariants {
			if v != "" && strings.Contains(lower, strings.ToLower(v)) {
				return true
			}
		}
		if e.RealCanonical != "" && strings.Contains(lower, strings.ToLower(e.RealCanonical)) {
			return true
		}
	}
	return false
}

// Entry is a convenience constructor.
func Entry(id string, t commonv1.PiiType, scope commonv1.SurrogateScope, real, surrogate string, realVars, surVars []string) *commonv1.MappingEntry {
	if len(realVars) == 0 {
		realVars = []string{real}
	}
	if len(surVars) == 0 {
		surVars = []string{surrogate}
	}
	return &commonv1.MappingEntry{
		EntryId:            id,
		Type:               t,
		Scope:              scope,
		RealCanonical:      real,
		RealVariants:       uniq(realVars),
		SurrogateCanonical: surrogate,
		SurrogateVariants:  uniq(surVars),
	}
}

func uniq(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		k := strings.ToLower(s)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, s)
	}
	return out
}

// AllMappings concatenates persona and task entries.
func AllMappings(persona, task []*commonv1.MappingEntry) []*commonv1.MappingEntry {
	out := make([]*commonv1.MappingEntry, 0, len(persona)+len(task))
	out = append(out, persona...)
	out = append(out, task...)
	return out
}

var _ = utf8.RuneCountInString
