package browser

import (
	"testing"
	"time"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
)

func TestI3PaymentHoldRequiresApproval(t *testing.T) {
	s := testService(t)
	s.Policy.AutoResolve = false
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-i3", SessionId: "sess-i3"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1", "localhost"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.navigate(t.Context(), task, 1, "http://127.0.0.1/payment"); err != nil {
		t.Fatal(err)
	}
	click := &browserv1.Action{Action: &browserv1.Action_Click{Click: &browserv1.ClickAction{
		Target: &browserv1.Target{Target: &browserv1.Target_Selector{Selector: "#pay-submit"}},
	}}}
	ack, err := s.act(t.Context(), task, 2, click)
	if err != nil {
		t.Fatal(err)
	}
	if ack.State != browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL || ack.ApprovalId == "" {
		t.Fatalf("expected hold %+v", ack)
	}
	if !s.Policy.HasDecision(policyv1.ActionClass_ACTION_CLASS_PAYMENT) {
		t.Fatal("PAYMENT not on chain before apply")
	}
	pending := s.Policy.Pending()
	if len(pending) != 1 {
		t.Fatalf("pending %d", len(pending))
	}
	if pending[0].Details == nil || pending[0].Details.Fields["last4"].GetStringValue() == "" {
		t.Fatalf("approval card missing last4: %+v", pending[0])
	}
	ss, _ := s.get(task)
	fp := ss.page.(*fakePage)
	fp.mu.Lock()
	before := fp.clicks
	fp.mu.Unlock()
	if _, err := s.Policy.Resolve(ack.ApprovalId, policyv1.ApprovalOutcome_APPROVAL_OUTCOME_APPROVED, "test"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		fp.mu.Lock()
		n := fp.clicks
		fp.mu.Unlock()
		if n > before {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("hold queue did not apply after approve")
}

func TestTakeoverBlocksAgent(t *testing.T) {
	s := testService(t)
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-to", SessionId: "sess-to"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Takeover(t.Context(), &browserv1.TakeoverRequest{Task: task, Start: true}); err != nil {
		t.Fatal(err)
	}
	ack, err := s.act(t.Context(), task, 1, &browserv1.Action{Action: &browserv1.Action_Click{Click: &browserv1.ClickAction{
		Target: &browserv1.Target{Target: &browserv1.Target_Selector{Selector: "#go"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if ack.ErrorCode != "TAKEOVER" {
		t.Fatalf("%+v", ack)
	}
}
