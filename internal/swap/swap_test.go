package swap

import (
	"strings"
	"testing"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
)

func TestRoundTripNameAndTicketForm(t *testing.T) {
	e := Entry("n", commonv1.PiiType_PII_TYPE_PERSON_NAME, commonv1.SurrogateScope_SURROGATE_SCOPE_PERSONA,
		"Dana Realtest", "Dana Cohen",
		[]string{"Dana Realtest", "REALTEST/DANA", "Realtest"},
		[]string{"Dana Cohen", "COHEN/DANA", "Cohen"},
	)
	page := "Passenger: Dana Realtest  ticket REALTEST/DANA"
	masked := Replace(page, []*commonv1.MappingEntry{e}, Tokenize)
	if strings.Contains(masked, "Realtest") || strings.Contains(masked, "REALTEST") {
		t.Fatalf("real leaked: %q", masked)
	}
	if !strings.Contains(masked, "Dana Cohen") && !strings.Contains(masked, "COHEN/DANA") {
		t.Fatalf("persona missing: %q", masked)
	}
	back := Replace(masked, []*commonv1.MappingEntry{e}, Detokenize)
	if !strings.Contains(back, "Dana Realtest") {
		t.Fatalf("detokenize: %q", back)
	}
}

func TestSecretsRedactedNotSurrogated(t *testing.T) {
	e := Entry("p", commonv1.PiiType_PII_TYPE_CREDENTIAL_PASSWORD, commonv1.SurrogateScope_SURROGATE_SCOPE_TASK,
		"skyfare-demo", "unused", nil, nil)
	got := Replace("pw=skyfare-demo", []*commonv1.MappingEntry{e}, Tokenize)
	if !strings.Contains(got, "[REDACTED:CREDENTIAL_PASSWORD]") {
		t.Fatalf("got %q", got)
	}
	if strings.Contains(got, "skyfare-demo") {
		t.Fatalf("secret leaked: %q", got)
	}
}

func TestLongestMatchWins(t *testing.T) {
	e := Entry("n", commonv1.PiiType_PII_TYPE_PERSON_NAME, commonv1.SurrogateScope_SURROGATE_SCOPE_PERSONA,
		"Dana Realtest", "Dana Cohen",
		[]string{"Dana Realtest", "Dana"},
		[]string{"Dana Cohen", "Dana"},
	)
	got := Replace("Dana Realtest booked", []*commonv1.MappingEntry{e}, Tokenize)
	if got != "Dana Cohen booked" {
		t.Fatalf("got %q", got)
	}
}
