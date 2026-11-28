package browser

import (
	"crypto/ed25519"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/agentauth"
	"github.com/az-said/clara-gateway/internal/cards"
)

func TestSignedIdentityHeadersOnNavigate(t *testing.T) {
	s := testService(t)
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-sig", SessionId: "sess-sig"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.navigate(t.Context(), task, 1, "http://127.0.0.1/login"); err != nil {
		t.Fatal(err)
	}
	ss, _ := s.get(task)
	fp := ss.page.(*fakePage)
	fp.mu.Lock()
	h := fp.headers
	fp.mu.Unlock()
	if h["Signature-Agent"] == "" || !strings.Contains(h["Signature-Input"], `tag="web-bot-auth"`) {
		t.Fatalf("missing signed identity headers: %v", h)
	}
}

func networkService(t *testing.T) (*Service, *agentauth.Key) {
	t.Helper()
	pub, prv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := testService(t)
	s.AgentKey = &agentauth.Key{ID: "test-registered-key", Profile: agentauth.VisaTAP, Pub: pub, Prv: prv}
	return s, s.AgentKey
}

func TestPayerTagBeforeCardSubstitution(t *testing.T) {
	s, k := networkService(t)
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-tap", SessionId: "sess-tap"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.navigate(t.Context(), task, 1, "http://127.0.0.1/payment"); err != nil {
		t.Fatal(err)
	}
	ss, _ := s.get(task)
	fp := ss.page.(*fakePage)
	verify := func(tags ...string) (*agentauth.Result, error) {
		fp.mu.Lock()
		h := http.Header{}
		for k, v := range fp.headers {
			h.Set(k, v)
		}
		fp.mu.Unlock()
		lookup := func(id string) (ed25519.PublicKey, bool) { return k.Pub, id == k.ID }
		return agentauth.Verify(h, "127.0.0.1", "/payment", time.Now(), lookup, agentauth.NewNonces(), tags...)
	}
	if r, err := verify(agentauth.TagBrowse); err != nil || r.Tag != agentauth.TagBrowse {
		t.Fatalf("navigate: %v %+v", err, r)
	}
	click := &browserv1.Action{Action: &browserv1.Action_Click{Click: &browserv1.ClickAction{
		Target: &browserv1.Target{Target: &browserv1.Target_Selector{Selector: "#pay-submit"}},
	}}}
	if _, err := s.act(t.Context(), task, 2, click); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if r, err := verify(agentauth.TagPay); err == nil && r.KeyID == "test-registered-key" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("pay click did not carry an agent-payer-auth signature")
}

func TestAgentIdentityFailsClosed(t *testing.T) {
	s := testService(t)
	s.AgentKey, s.AgentKeyErr = nil, errors.New("visa-tap needs CLARA_AGENT_KEYID and CLARA_AGENT_KEY_FILE")
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-closed", SessionId: "sess-closed"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1"},
	}); err != nil {
		t.Fatal(err)
	}
	ack, err := s.navigate(t.Context(), task, 1, "http://127.0.0.1/login")
	if err != nil {
		t.Fatal(err)
	}
	ss, _ := s.get(task)
	if ack.ErrorCode != "AGENT_IDENTITY" || ss.page.URL() == "http://127.0.0.1/login" {
		t.Fatalf("navigate went out without a signature: %+v", ack)
	}
}

func TestVirtualCardSubstitutedAtPay(t *testing.T) {
	s := testService(t)
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-virt", SessionId: "sess-virt"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	vc, err := cards.Issue(s.Vault, cards.IssueRequest{Task: task, Employee: emp, CapCents: 61200, Merchant: "skyfare.test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.navigate(t.Context(), task, 1, "http://127.0.0.1/payment"); err != nil {
		t.Fatal(err)
	}
	click := &browserv1.Action{Action: &browserv1.Action_Click{Click: &browserv1.ClickAction{
		Target: &browserv1.Target{Target: &browserv1.Target_Selector{Selector: "#pay-submit"}},
	}}}
	if _, err := s.act(t.Context(), task, 2, click); err != nil {
		t.Fatal(err)
	}
	ss, _ := s.get(task)
	fp := ss.page.(*fakePage)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		fp.mu.Lock()
		pan := fp.fills["#card_number, input[name=card_number]"]
		fp.mu.Unlock()
		if pan == vc.Pan {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("want virtual pan, got %q", fp.fills)
}
