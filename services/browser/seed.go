package browser

import (
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/internal/vaultmem"
)

// Persona used in tests — synthetic, disjoint from testdata/canaries.json.
const (
	PersonaName     = seed.PersonaName
	PersonaEmail    = seed.PersonaEmail
	PersonaPhone    = seed.PersonaPhone
	PersonaDOB      = seed.PersonaDOB
	PersonaPassport = seed.PersonaPassport
	PersonaPAN      = seed.PersonaPAN
	PersonaExpiry   = seed.PersonaExpiry
	PersonaCVV      = seed.PersonaCVV
)

// SeedTask loads canary identity 1 as the employee's real values and a
// disjoint persona as surrogates.
func SeedTask(v *vaultmem.Vault, task *commonv1.TaskRef, emp *commonv1.EmployeeRef, fixtureHost string) error {
	return seed.Task(v, task, emp, nil, fixtureHost)
}

func canariesPath() string {
	return seed.CanariesPath()
}
