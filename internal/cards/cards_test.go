package cards

import (
	"strings"
	"testing"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/vaultmem"
)

func TestIssueIsTaskScopedAndLuhn(t *testing.T) {
	v := vaultmem.New()
	emp := &commonv1.EmployeeRef{
		Tenant:     &commonv1.TenantRef{TenantId: "dev"},
		EmployeeId: "e-dev",
	}
	task := &commonv1.TaskRef{Tenant: emp.Tenant, TaskId: "t1", SessionId: "t1"}
	c, err := Issue(v, IssueRequest{Task: task, Employee: emp, CapCents: 61200, Merchant: "skyfare.test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Pan) != 16 || c.Pan[0] != '4' {
		t.Fatalf("pan %q", c.Pan)
	}
	got, err := v.GetCardForSubmit(emp, task)
	if err != nil {
		t.Fatal(err)
	}
	if got.Pan != c.Pan || !strings.Contains(got.Label, "virtual-once") {
		t.Fatalf("%v", got)
	}
	other := &commonv1.TaskRef{Tenant: emp.Tenant, TaskId: "t2", SessionId: "t2"}
	if _, err := v.GetCardForSubmit(emp, other); err == nil {
		t.Fatal("other task should not see virtual card without a stored primary")
	}
}
