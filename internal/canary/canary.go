// Package canary generates deterministic, obviously-synthetic PII canaries
// and scans captured agent-bound traffic for them.
//
// Canaries are the only "PII-shaped" values allowed anywhere in this
// repository (spec §9.3). Every test session seeds them into the
// vault; a byte-level scan of everything that was sent toward an agent
// provider must never find one (§9.2). The variant expansion here is the
// CI-side mirror of the variant sets clara-mask builds (§6.2): if the real
// pipeline misses a rendering of a value, this gate is what catches it.
package canary

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"sort"
)

// Type mirrors clara.common.v1.PiiType names for the subset canaries cover.
type Type string

const (
	TypePersonName     Type = "PERSON_NAME"
	TypeEmail          Type = "EMAIL"
	TypePhone          Type = "PHONE"
	TypeDateOfBirth    Type = "DATE_OF_BIRTH"
	TypeStreetAddress  Type = "STREET_ADDRESS"
	TypePassportNumber Type = "PASSPORT_NUMBER"
	TypeCardPAN        Type = "CARD_PAN"
)

// Canary is one synthetic sensitive value.
type Canary struct {
	ID    string `json:"id"`
	Type  Type   `json:"type"`
	Value string `json:"value"`
	// Parts holds structured components where variants need them
	// (given/family name, phone digits, ...).
	Parts map[string]string `json:"parts,omitempty"`
}

// Set is the committed canary file.
type Set struct {
	// Seed makes the set reproducible; `canary verify` regenerates from it.
	Seed    string   `json:"seed"`
	Version int      `json:"version"`
	Count   int      `json:"count"`
	Items   []Canary `json:"canaries"`
}

// CurrentVersion is bumped whenever the generator's output for a given seed
// would change.
const CurrentVersion = 1

// Load reads a Set from disk.
func Load(path string) (*Set, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Set
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &s, nil
}

// Save writes a Set as stable, indented JSON.
func (s *Set) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Generate produces `count` identities' worth of canaries deterministically
// from `seed`. One identity yields one canary of each Type.
func Generate(seed string, count int) *Set {
	sum := sha256.Sum256([]byte("clara-canary-v1:" + seed))
	var key [32]byte
	copy(key[:], sum[:])
	r := rand.New(rand.NewChaCha8(key))

	s := &Set{Seed: seed, Version: CurrentVersion, Count: count}
	usedFamily := map[string]bool{}
	for i := 1; i <= count; i++ {
		given := pick(r, givenNames)
		family := pick(r, familyNames)
		for usedFamily[family] && len(usedFamily) < len(familyNames) {
			family = pick(r, familyNames)
		}
		usedFamily[family] = true
		tag := fmt.Sprintf("%04x", r.IntN(0xffff))

		s.Items = append(s.Items,
			Canary{
				ID: fmt.Sprintf("name-%d", i), Type: TypePersonName,
				Value: given + " " + family,
				Parts: map[string]string{"given": given, "family": family},
			},
			Canary{
				ID: fmt.Sprintf("email-%d", i), Type: TypeEmail,
				// .invalid is reserved (RFC 2606) and can never be a real mailbox.
				Value: fmt.Sprintf("%s.%s.%s@canary.invalid", lower(given), lower(family), tag),
			},
			Canary{
				ID: fmt.Sprintf("phone-%d", i), Type: TypePhone,
				// 555-01xx is the North American fictional range.
				Value: fmt.Sprintf("+1%03d555%04d", 200+r.IntN(700), 100+r.IntN(100)),
			},
			Canary{
				ID: fmt.Sprintf("dob-%d", i), Type: TypeDateOfBirth,
				Value: fmt.Sprintf("%04d-%02d-%02d", 1960+r.IntN(40), 1+r.IntN(12), 1+r.IntN(28)),
			},
			Canary{
				ID: fmt.Sprintf("address-%d", i), Type: TypeStreetAddress,
				Value: fmt.Sprintf("%d %s %s", 100+r.IntN(9800), pick(r, streetNames), pick(r, streetKinds)),
			},
			Canary{
				ID: fmt.Sprintf("passport-%d", i), Type: TypePassportNumber,
				// Letter + 8 digits, US-style shape.
				Value: fmt.Sprintf("%c%08d", 'A'+rune(r.IntN(26)), r.IntN(100000000)),
			},
			Canary{
				ID: fmt.Sprintf("pan-%d", i), Type: TypeCardPAN,
				Value: luhnPAN(r),
			},
		)
	}
	return s
}

// luhnPAN returns a Luhn-valid 16-digit PAN. The prefix 999 is not an
// issued IIN/BIN range for any brand, so a canary PAN can never collide
// with a live card while still exercising the Luhn-based deterministic
// detector stage.
func luhnPAN(r *rand.Rand) string {
	digits := make([]int, 16)
	digits[0], digits[1], digits[2] = 9, 9, 9
	for i := 3; i < 15; i++ {
		digits[i] = r.IntN(10)
	}
	// Compute check digit.
	sum := 0
	for i := 14; i >= 0; i-- {
		d := digits[i]
		if (14-i)%2 == 0 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	digits[15] = (10 - sum%10) % 10
	out := make([]byte, 16)
	for i, d := range digits {
		out[i] = byte('0' + d)
	}
	return string(out)
}

// LuhnValid reports whether a digit string passes the Luhn check.
func LuhnValid(digits string) bool {
	sum := 0
	alt := false
	for i := len(digits) - 1; i >= 0; i-- {
		c := digits[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return len(digits) > 0 && sum%10 == 0
}

func pick(r *rand.Rand, xs []string) string { return xs[r.IntN(len(xs))] }

// Sorted returns canaries ordered by ID for stable output.
func (s *Set) Sorted() []Canary {
	out := append([]Canary(nil), s.Items...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
