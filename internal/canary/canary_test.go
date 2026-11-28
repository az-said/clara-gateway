package canary

import (
	"reflect"
	"strings"
	"testing"
)

func TestGenerateIsDeterministic(t *testing.T) {
	a := Generate("seed-a", 3)
	b := Generate("seed-a", 3)
	if !reflect.DeepEqual(a.Items, b.Items) {
		t.Fatal("same seed produced different canaries")
	}
	c := Generate("seed-b", 3)
	if reflect.DeepEqual(a.Items, c.Items) {
		t.Fatal("different seeds produced identical canaries")
	}
	if len(a.Items) != 3*7 {
		t.Fatalf("expected 21 canaries, got %d", len(a.Items))
	}
}

func TestGeneratedValuesAreObviouslySynthetic(t *testing.T) {
	s := Generate("synthetic", 5)
	for _, c := range s.Items {
		switch c.Type {
		case TypeEmail:
			if !strings.HasSuffix(c.Value, "@canary.invalid") {
				t.Errorf("email %q must use the reserved .invalid TLD", c.Value)
			}
		case TypePhone:
			if !strings.Contains(c.Value, "555") {
				t.Errorf("phone %q must be in the fictional 555 range", c.Value)
			}
		case TypeCardPAN:
			if !strings.HasPrefix(c.Value, "999") {
				t.Errorf("PAN %q must use the unissued 999 prefix", c.Value)
			}
			if !LuhnValid(c.Value) {
				t.Errorf("PAN %q must be Luhn-valid so the deterministic detector sees it", c.Value)
			}
		}
	}
}

func TestLuhn(t *testing.T) {
	if !LuhnValid("4539578763621486") {
		t.Error("known-valid Luhn number rejected")
	}
	if LuhnValid("4539578763621487") {
		t.Error("invalid Luhn number accepted")
	}
	if LuhnValid("") || LuhnValid("12a4") {
		t.Error("garbage accepted")
	}
}

func TestNameVariants(t *testing.T) {
	c := Canary{ID: "n", Type: TypePersonName, Value: "Marisol Quintrell",
		Parts: map[string]string{"given": "Marisol", "family": "Quintrell"}}
	got := map[string]bool{}
	for _, v := range Variants(c) {
		got[v.Text] = true
	}
	for _, want := range []string{"Marisol Quintrell", "Quintrell, Marisol", "Quintrell/Marisol", "M. Quintrell", "Marisol Q.", "MarisolQuintrell", "Quintrell"} {
		if !got[want] {
			t.Errorf("missing name variant %q", want)
		}
	}
}

func TestScanFindsRenderings(t *testing.T) {
	s := &Set{Items: []Canary{
		{ID: "name", Type: TypePersonName, Value: "Marisol Quintrell", Parts: map[string]string{"given": "Marisol", "family": "Quintrell"}},
		{ID: "pan", Type: TypeCardPAN, Value: "9990123456789010"},
		{ID: "phone", Type: TypePhone, Value: "+12125550147"},
		{ID: "dob", Type: TypeDateOfBirth, Value: "1987-03-14"},
		{ID: "email", Type: TypeEmail, Value: "marisol.quintrell.7f3a@canary.invalid"},
	}}
	sc := NewScanner(s)
	cases := map[string]string{
		"exact name":          "Passenger: Marisol Quintrell",
		"upper ticket name":   "QUINTRELL/MARISOL MS",
		"name split by nl":    "Marisol\n   Quintrell",
		"name with nbsp":      "Marisol\u00a0Quintrell",
		"pan grouped":         "card 9990 1234 5678 9010 exp 12/30",
		"pan odd grouping":    "9990-12345678-9010",
		"pan spaced digits":   "9 9 9 0 1 2 3 4 5 6 7 8 9 0 1 0",
		"phone national":      "call (212) 555-0147",
		"phone dotted":        "212.555.0147",
		"dob us":              "DOB 03/14/1987",
		"dob ticket":          "14MAR87",
		"dob long":            "born March 14, 1987",
		"email urlencoded":    "mailto=marisol.quintrell.7f3a%40canary.invalid",
		"json escaped string": `{"traveler":"Marisol Quintrell"}`,
	}
	for name, text := range cases {
		hits := sc.ScanBytes("t", []byte(text))
		if len(hits) == 0 {
			t.Errorf("%s: expected a hit in %q", name, text)
		}
	}
	clean := []string{
		"Passenger: Dana Cohen, PNR XK9P2Q",
		"card 4111 1111 1111 1111",
		"call (212) 555-0199",
		"DOB 03/15/1987",
		"Quint and Marisa went to the market",
	}
	for _, text := range clean {
		if hits := sc.ScanBytes("t", []byte(text)); len(hits) != 0 {
			t.Errorf("false positive in %q: %v", text, hits)
		}
	}
}

func TestScanBinaryContent(t *testing.T) {
	s := &Set{Items: []Canary{{ID: "pp", Type: TypePassportNumber, Value: "X91827364"}}}
	sc := NewScanner(s)
	blob := append([]byte{0x89, 'P', 'N', 'G', 0, 0xff, 0xfe}, []byte("tEXtComment x91827364")...)
	blob = append(blob, 0x00, 0xc3, 0x28) // invalid UTF-8 tail
	if hits := sc.ScanBytes("img.png", blob); len(hits) != 1 {
		t.Fatalf("expected 1 hit in binary blob, got %v", hits)
	}
}

func TestHitLineNumbers(t *testing.T) {
	s := &Set{Items: []Canary{{ID: "pp", Type: TypePassportNumber, Value: "X91827364"}}}
	sc := NewScanner(s)
	hits := sc.ScanBytes("f", []byte("line1\nline2\npassport X91827364\n"))
	if len(hits) != 1 || hits[0].Line != 3 {
		t.Fatalf("expected one hit on line 3, got %v", hits)
	}
}
