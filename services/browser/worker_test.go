package browser

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"github.com/az-said/clara-gateway/internal/vaultmem"
)

const testToken = "clara-worker-token-for-tests-32ch"

func testService(t *testing.T) *Service {
	t.Helper()
	set, err := canary.Load(canariesPath())
	if err != nil {
		t.Fatal(err)
	}
	s := New(vaultmem.New(), policyeval.New(), canary.NewScanner(set))
	s.Fake = true
	s.Policy.AutoResolve = true
	return s
}

func TestWorkerAuthAndHealth(t *testing.T) {
	s := testService(t)
	ts := httptest.NewServer(s.WorkerHTTP(testToken))
	t.Cleanup(ts.Close)
	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("health %d", resp.StatusCode)
	}
	resp, err = http.Get(ts.URL + "/sessions")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("unauth %d", resp.StatusCode)
	}
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	errObj, _ := body["error"].(map[string]any)
	if errObj["code"] != "UNAUTHORIZED" {
		t.Fatalf("%v", body)
	}
}

func TestExactlyOnceSeq(t *testing.T) {
	s := testService(t)
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-i2", SessionId: "sess-i2"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	_, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1", "localhost"},
	})
	if err != nil {
		t.Fatal(err)
	}
	click := &browserv1.Action{Action: &browserv1.Action_Click{Click: &browserv1.ClickAction{
		Target: &browserv1.Target{Target: &browserv1.Target_Selector{Selector: "#go"}},
	}}}
	a1, err := s.act(t.Context(), task, 7, click)
	if err != nil {
		t.Fatal(err)
	}
	if !a1.Applied || a1.Duplicate {
		t.Fatalf("first %+v", a1)
	}
	a2, err := s.act(t.Context(), task, 7, click)
	if err != nil {
		t.Fatal(err)
	}
	if !a2.Duplicate || a2.Applied {
		t.Fatalf("dup %+v", a2)
	}
	ss, _ := s.get(task)
	fp := ss.page.(*fakePage)
	fp.mu.Lock()
	n := fp.clicks
	fp.mu.Unlock()
	if n != 1 {
		t.Fatalf("clicked %d times (I2)", n)
	}
}

func TestBlockedURL(t *testing.T) {
	s := testService(t)
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-al", SessionId: "sess-al"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	_ = SeedTask(s.Vault, task, emp, "127.0.0.1")
	_, _ = s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1"},
	})
	ack, err := s.navigate(t.Context(), task, 1, "https://evil.example/")
	if err != nil {
		t.Fatal(err)
	}
	if ack.ErrorCode != "BLOCKED_URL" {
		t.Fatalf("%+v", ack)
	}
}

func TestReadMasksSeededName(t *testing.T) {
	s := testService(t)
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: "task-i1", SessionId: "sess-i1"}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	_, _ = s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1"},
	})
	ss, _ := s.get(task)
	fp := ss.page.(*fakePage)
	set, _ := canary.Load(canariesPath())
	real := set.Items[0].Value
	fp.mu.Lock()
	fp.text = "Passenger " + real
	fp.html = "<p>" + real + "</p>"
	fp.mu.Unlock()
	resp, err := s.Read(t.Context(), &browserv1.ReadRequest{Task: task})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(resp.MaskedText, real) {
		t.Fatalf("I1 leak: %q", resp.MaskedText)
	}
	if !strings.Contains(resp.MaskedText, PersonaName) {
		t.Fatalf("expected persona, got %q", resp.MaskedText)
	}
}

func TestMCPToolsList(t *testing.T) {
	s := testService(t)
	ts := httptest.NewServer(s.WorkerHTTP(testToken))
	t.Cleanup(ts.Close)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	req, _ := http.NewRequest("POST", ts.URL+"/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(b, []byte("snapshot")) || !bytes.Contains(b, []byte("request_secure_input")) {
		t.Fatalf("%s", b)
	}
}
