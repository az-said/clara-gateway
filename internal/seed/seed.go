// Package seed loads canary identity 1 as employee reals and a disjoint
// persona as surrogates (Phase 3/4 test and Clara demo tasks).
package seed

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/az-said/clara-gateway/fixtures/skyfare"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/swap"
	"github.com/az-said/clara-gateway/internal/vaultmem"
)

// Persona used in tests — synthetic, disjoint from testdata/canaries.json.
const (
	PersonaName     = "Dana Cohen"
	PersonaEmail    = "dana.cohen.p3@relay.clara.example"
	PersonaPhone    = "+15555550199"
	PersonaDOB      = "1985-04-12"
	PersonaPassport = "X10987654"
	PersonaPAN      = "4539578763621486"
	PersonaExpiry   = "12/39"
	PersonaCVV      = "123"
)

// Task loads canary identity 1 as the employee's real values and a
// disjoint persona as surrogates. Provider is required for Option B keys
// (ADR 0036); nil defaults to openmuse for fixture callers.
func Task(v *vaultmem.Vault, task *commonv1.TaskRef, emp *commonv1.EmployeeRef, provider *commonv1.ProviderRef, fixtureHost string) error {
	if provider == nil || provider.ProviderId == "" {
		provider = &commonv1.ProviderRef{ProviderId: "openmuse"}
	}
	if _, _, err := v.CreateTaskKeys(task, emp, provider); err != nil {
		return err
	}
	set, err := canary.Load(CanariesPath())
	if err != nil {
		return err
	}
	byType := map[canary.Type]canary.Canary{}
	for _, c := range set.Items {
		if _, ok := byType[c.Type]; !ok {
			byType[c.Type] = c
		}
	}
	add := func(t commonv1.PiiType, real, sur string, extraReal, extraSur []string) {
		var rv, sv []string
		if c, ok := byType[piiToCanary(t)]; ok {
			for _, v := range canary.Variants(c) {
				rv = append(rv, v.Text)
			}
		}
		rv = append(rv, extraReal...)
		sv = append([]string{sur}, extraSur...)
		e := swap.Entry(t.String(), t, commonv1.SurrogateScope_SURROGATE_SCOPE_PERSONA, real, sur, rv, sv)
		_ = v.AppendPersonaMappings(task, []*commonv1.MappingEntry{e})
	}
	name := byType[canary.TypePersonName]
	add(commonv1.PiiType_PII_TYPE_PERSON_NAME, name.Value, PersonaName,
		[]string{name.Parts["family"], name.Parts["given"] + " " + name.Parts["family"]},
		[]string{"Dana Cohen", "COHEN/DANA", "Cohen", "Dana"})
	add(commonv1.PiiType_PII_TYPE_EMAIL, byType[canary.TypeEmail].Value, PersonaEmail, nil, []string{PersonaEmail})
	add(commonv1.PiiType_PII_TYPE_PHONE, byType[canary.TypePhone].Value, PersonaPhone, nil, []string{PersonaPhone, "5555550199"})
	add(commonv1.PiiType_PII_TYPE_DATE_OF_BIRTH, byType[canary.TypeDateOfBirth].Value, PersonaDOB, nil, []string{PersonaDOB})
	add(commonv1.PiiType_PII_TYPE_PASSPORT_NUMBER, byType[canary.TypePassportNumber].Value, PersonaPassport, nil, []string{PersonaPassport})
	add(commonv1.PiiType_PII_TYPE_CARD_PAN, byType[canary.TypeCardPAN].Value, PersonaPAN, nil, []string{PersonaPAN})
	add(commonv1.PiiType_PII_TYPE_STREET_ADDRESS, byType[canary.TypeStreetAddress].Value, "100 Persona Way", nil, []string{"100 Persona Way"})

	v.StoreCredential(&vaultv1.Credential{
		Employee: emp, Name: "skyfare", SiteDomain: fixtureHost,
		Username: skyfare.LoginEmail, Password: skyfare.LoginPassword,
	})
	v.StoreCard(&vaultv1.Card{
		Employee: emp, Label: "primary", Pan: byType[canary.TypeCardPAN].Value,
		ExpiryMonth: "12", ExpiryYear: "2039", Cvv: "737",
		CardholderName: name.Value, Brand: "Visa",
	})
	_, _ = v.StoreFile(&vaultv1.StoreFileRequest{
		Task: task, Class: vaultv1.FileClass_FILE_CLASS_USER_UPLOAD,
		RealFilename: "passport-real.pdf", MaskedFilename: "passport-persona.pdf",
		MimeType: "application/pdf", Content: skyfare.SimplePDF([]string{"PASSPORT", name.Value, byType[canary.TypePassportNumber].Value}),
	})
	_, _, _ = v.GetOrCreatePersona(emp, provider)
	return nil
}

func piiToCanary(t commonv1.PiiType) canary.Type {
	switch t {
	case commonv1.PiiType_PII_TYPE_PERSON_NAME:
		return canary.TypePersonName
	case commonv1.PiiType_PII_TYPE_EMAIL:
		return canary.TypeEmail
	case commonv1.PiiType_PII_TYPE_PHONE:
		return canary.TypePhone
	case commonv1.PiiType_PII_TYPE_DATE_OF_BIRTH:
		return canary.TypeDateOfBirth
	case commonv1.PiiType_PII_TYPE_STREET_ADDRESS:
		return canary.TypeStreetAddress
	case commonv1.PiiType_PII_TYPE_PASSPORT_NUMBER:
		return canary.TypePassportNumber
	case commonv1.PiiType_PII_TYPE_CARD_PAN:
		return canary.TypeCardPAN
	}
	return ""
}

// CanariesPath walks up from this file to testdata/canaries.json.
func CanariesPath() string {
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(file)
	for i := 0; i < 8; i++ {
		p := filepath.Join(dir, "testdata", "canaries.json")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		dir = filepath.Dir(dir)
	}
	return "testdata/canaries.json"
}
