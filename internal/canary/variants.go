package canary

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Variant is one rendering of a canary that a leak might take.
type Variant struct {
	CanaryID string
	Type     Type
	Text     string
	// Digits is set for numeric types: the variant is also matched against
	// the digit-only projection of the scanned content.
	Digits string
}

// Variants expands a canary into the renderings clara-mask must also catch
// (spec §6.2 "canonical + variants"). Matching is case-insensitive
// and whitespace-collapsed at scan time, so this list does not need to
// enumerate case or spacing differences.
func Variants(c Canary) []Variant {
	var out []Variant
	add := func(texts ...string) {
		for _, t := range texts {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			out = append(out, Variant{CanaryID: c.ID, Type: c.Type, Text: t})
		}
	}
	switch c.Type {
	case TypePersonName:
		given, family := c.Parts["given"], c.Parts["family"]
		add(c.Value)
		if given != "" && family != "" {
			add(
				family+", "+given,        // Last, First
				family+"/"+given,         // LAST/FIRST ticket form
				given+" "+family[:1]+".", // First L.
				given[:1]+". "+family,    // F. Last
				given+family,             // concatenated (usernames)
				given+"."+family,         // dotted (emails, handles)
				given+"_"+family,         // underscored
				family+" "+given,         // Last First
				family,                   // distinctive by construction
			)
		}
	case TypeEmail:
		add(c.Value, url.QueryEscape(c.Value))
		if at := strings.IndexByte(c.Value, '@'); at > 0 {
			add(c.Value[:at] + " at " + c.Value[at+1:])
		}
	case TypePhone:
		d := digitsOnly(c.Value)
		out = append(out, Variant{CanaryID: c.ID, Type: c.Type, Text: c.Value, Digits: d})
		if len(d) == 11 && d[0] == '1' {
			nat := d[1:]
			a, b, l := nat[0:3], nat[3:6], nat[6:]
			add(
				fmt.Sprintf("(%s) %s-%s", a, b, l),
				fmt.Sprintf("%s-%s-%s", a, b, l),
				fmt.Sprintf("%s.%s.%s", a, b, l),
				fmt.Sprintf("%s %s %s", a, b, l),
				fmt.Sprintf("+1 %s %s %s", a, b, l),
				fmt.Sprintf("+1-%s-%s-%s", a, b, l),
				fmt.Sprintf("+1 (%s) %s-%s", a, b, l),
				nat,
			)
			out = append(out, Variant{CanaryID: c.ID, Type: c.Type, Text: nat, Digits: nat})
		}
	case TypeCardPAN:
		d := digitsOnly(c.Value)
		out = append(out, Variant{CanaryID: c.ID, Type: c.Type, Text: d, Digits: d})
		if len(d) == 16 {
			g := []string{d[0:4], d[4:8], d[8:12], d[12:16]}
			add(strings.Join(g, " "), strings.Join(g, "-"), strings.Join(g, "."))
		}
	case TypePassportNumber:
		add(c.Value)
		if len(c.Value) > 4 {
			add(c.Value[:1] + " " + c.Value[1:])
		}
	case TypeDateOfBirth:
		add(c.Value)
		if t, err := time.Parse("2006-01-02", c.Value); err == nil {
			add(
				t.Format("01/02/2006"),
				t.Format("02/01/2006"),
				t.Format("1/2/2006"),
				t.Format("2/1/2006"),
				t.Format("02.01.2006"),
				t.Format("02-01-2006"),
				t.Format("January 2, 2006"),
				t.Format("2 January 2006"),
				t.Format("Jan 2, 2006"),
				t.Format("02 Jan 2006"),
				t.Format("2 Jan 2006"),
				strings.ToUpper(t.Format("02Jan06")), // 14MAR87 ticket form
				strings.ToUpper(t.Format("02Jan2006")),
				t.Format("20060102"),
			)
		}
	case TypeStreetAddress:
		add(c.Value)
		for long, short := range streetAbbrev {
			if strings.HasSuffix(c.Value, " "+long) {
				add(strings.TrimSuffix(c.Value, long) + short)
			}
		}
	default:
		add(c.Value)
	}
	return dedupe(out)
}

// AllVariants expands every canary in the set.
func AllVariants(s *Set) []Variant {
	var out []Variant
	for _, c := range s.Items {
		out = append(out, Variants(c)...)
	}
	return out
}

var streetAbbrev = map[string]string{
	"Lane": "Ln", "Avenue": "Ave", "Road": "Rd", "Court": "Ct", "Drive": "Dr", "Terrace": "Ter",
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func lower(s string) string { return strings.ToLower(s) }

func dedupe(vs []Variant) []Variant {
	seen := map[string]bool{}
	out := vs[:0]
	for _, v := range vs {
		k := v.CanaryID + "\x00" + strings.ToLower(v.Text) + "\x00" + v.Digits
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, v)
	}
	return out
}
