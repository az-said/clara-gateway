// Package cards issues task-scoped virtual one-time cards (Phase 7, ADR 0033).
// The in-memory issuer is not Privacy.com / Stripe Issuing; production swaps
// the Issuer implementation. Substitution still happens in clara-browser.
package cards

import (
	"crypto/rand"
	"fmt"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/vaultmem"
)

// IssueRequest is a budget-capped card for one task.
type IssueRequest struct {
	Task     *commonv1.TaskRef
	Employee *commonv1.EmployeeRef
	CapCents int
	Merchant string
}

// Issue writes a Luhn-valid PAN into the vault under the task. The PAN uses
// Clara's fiction IIN 400050 (neither a test BIN checkout will reject nor an
// issued consumer range in the starter denylist).
func Issue(v *vaultmem.Vault, req IssueRequest) (*vaultv1.Card, error) {
	if v == nil || req.Task == nil {
		return nil, fmt.Errorf("vault and task required")
	}
	pan := luhnPAN()
	name := "CLARA VIRTUAL"
	if req.Employee != nil {
		name = "CLARA VIRTUAL " + req.Employee.EmployeeId
	}
	c := &vaultv1.Card{
		CardId:         "virt-" + req.Task.TaskId,
		Employee:       req.Employee,
		Label:          fmt.Sprintf("virtual-once cap=%d %s", req.CapCents, req.Merchant),
		Pan:            pan,
		ExpiryMonth:    "12",
		ExpiryYear:     "2039",
		Cvv:            "737",
		CardholderName: name,
		Brand:          "Visa",
	}
	if err := v.StoreVirtualCard(req.Task, c); err != nil {
		return nil, err
	}
	return c, nil
}

func luhnPAN() string {
	body := make([]byte, 9)
	_, _ = rand.Read(body)
	digits := "400050"
	for _, b := range body {
		digits += string('0' + (b % 10))
	}
	sum := 0
	alt := true
	for i := len(digits) - 1; i >= 0; i-- {
		n := int(digits[i] - '0')
		if alt {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
		alt = !alt
	}
	check := (10 - (sum % 10)) % 10
	return digits + string('0'+byte(check))
}
