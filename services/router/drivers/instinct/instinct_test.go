package instinct

import (
	"strings"
	"testing"
)

func TestComposeIsVisibleAndPointsAtProjection(t *testing.T) {
	out := Compose(Prompt{
		Task:          "book SF101 for Dana Cohen",
		ProjectionURL: "http://127.0.0.1:8790/s/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa?t=abc",
	})
	if !strings.Contains(out, "<duo_instructions>") || !strings.Contains(out, "</duo_instructions>") {
		t.Fatal("instruction block missing")
	}
	if !strings.Contains(out, "http://127.0.0.1:8790/s/") {
		t.Fatal("projection URL missing")
	}
	if !strings.Contains(out, "<task>") || !strings.Contains(out, "Dana Cohen") {
		t.Fatal("masked task missing")
	}
	if strings.Contains(out, "hidden") || strings.Contains(out, "display:none") {
		t.Fatal("must not hide instructions")
	}
}

func TestClassifyReplies(t *testing.T) {
	cases := []struct {
		in   string
		want Kind
	}{
		{"Looking at the flights now.", KindProgress},
		{"What is the company name on the booking?", KindQuestion},
		{"DONE: booked SF101. Confirmation 97XNVU.", KindFinal},
		{"Never mind, stop.", KindCancel},
		{"Booked. Confirmation ABC123 for Dana Cohen.", KindFinal},
	}
	for _, c := range cases {
		if g := Classify(c.in); g != c.want {
			t.Errorf("%q: got %s want %s", c.in, g, c.want)
		}
	}
}
