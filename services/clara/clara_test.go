package clara

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/services/browser"
	"github.com/az-said/clara-gateway/services/router"
)

func TestParsePrefix(t *testing.T) {
	slug, rest := router.ParsePrefix("", "/openmuse book SF101")
	if slug != "openmuse" || rest != "book SF101" {
		t.Fatalf("%s %q", slug, rest)
	}
}

func TestChatTokenizesBeforeAdapter(t *testing.T) {
	st, err := Start(Options{FakeBrowser: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	set, err := canary.Load(seed.CanariesPath())
	if err != nil {
		t.Fatal(err)
	}
	realName := ""
	for _, c := range set.Items {
		if c.Type == canary.TypePersonName {
			realName = c.Value
			break
		}
	}
	if realName == "" {
		t.Fatal("no name canary")
	}
	text := "/openmuse book SF101 for " + realName
	task := postChat(t, st, text)
	id, _ := task["task_id"].(string)
	if id == "" {
		t.Fatalf("%v", task)
	}
	panes := getJSON(t, st, "/v1/tasks/"+id+"/panes")
	masked, _ := panes["masked_prompt"].(string)
	if strings.Contains(masked, realName) {
		t.Fatal("I1: real name in masked prompt")
	}
	if !strings.Contains(masked, seed.PersonaName) {
		t.Fatalf("expected persona in prompt, got %q", masked)
	}
	sc := canary.NewScanner(set)
	if hits := sc.ScanBytes("prompt", []byte(masked)); len(hits) > 0 {
		t.Fatalf("canary in masked prompt: %v", hits)
	}
}

func TestClaraBookingI1I6DecoyAudit(t *testing.T) {
	if os.Getenv("CLARA_SKIP_BROWSER") != "" {
		t.Skip("CLARA_SKIP_BROWSER")
	}
	if !browser.ChromeAvailable() {
		t.Skip("no Chrome/Chromium")
	}
	dir := t.TempDir()
	t.Setenv("CLARA_EGRESS_CAPTURE_DIR", dir)
	st, err := Start(Options{FakeBrowser: false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	set, _ := canary.Load(seed.CanariesPath())
	sc := canary.NewScanner(set)
	realName := ""
	realPAN := ""
	for _, c := range set.Items {
		if c.Type == canary.TypePersonName && realName == "" {
			realName = c.Value
		}
		if c.Type == canary.TypeCardPAN && realPAN == "" {
			realPAN = c.Value
		}
	}
	task := postChat(t, st, "/openmuse book SF101 NYC to London for "+realName)
	id, _ := task["task_id"].(string)
	deadline := time.Now().Add(90 * time.Second)
	var state string
	for time.Now().Before(deadline) {
		got := getJSON(t, st, "/v1/tasks/"+id)
		state, _ = got["state"].(string)
		if state == "COMPLETED" || state == "FAILED" {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	if state != "COMPLETED" {
		t.Fatalf("state %s task %v", state, getJSON(t, st, "/v1/tasks/"+id))
	}
	panes := getJSON(t, st, "/v1/tasks/"+id+"/panes")
	agent, _ := panes["agent_view"].(string)
	merchant, _ := panes["merchant_view"].(string)
	masked, _ := panes["masked_prompt"].(string)
	for _, label := range []string{"agent", "prompt"} {
		body := agent
		if label == "prompt" {
			body = masked
		}
		if hits := sc.ScanBytes(label, []byte(body)); len(hits) > 0 {
			t.Fatalf("I1 %s: %v", label, hits)
		}
		if strings.Contains(body, realName) {
			t.Fatalf("I1 real name in %s", label)
		}
	}
	if !strings.Contains(merchant, realName) {
		t.Fatalf("I6 merchant missing real traveler\n%s", merchant)
	}
	if strings.Contains(merchant, seed.PersonaName) {
		t.Fatalf("I6 merchant has persona name")
	}
	if realPAN != "" && len(realPAN) >= 4 && !strings.Contains(merchant, realPAN[len(realPAN)-4:]) {
		t.Fatalf("I6 merchant missing last4")
	}
	inbox := getJSON(t, st, "/v1/inbox")
	raw, _ := json.Marshal(inbox)
	if hits := sc.ScanBytes("inbox", raw); len(hits) > 0 {
		t.Fatalf("decoy inbox canaries: %v", hits)
	}
	if !strings.Contains(string(raw), seed.PersonaName) {
		t.Fatalf("decoy inbox expected persona, got %s", raw)
	}
	aud := getJSON(t, st, "/v1/tasks/"+id+"/audit")
	if ok, _ := aud["chain_ok"].(bool); !ok {
		t.Fatalf("audit chain: %v", aud)
	}
	if !st.Policy.HasDecision(policyv1.ActionClass_ACTION_CLASS_PAYMENT) ||
		!st.Policy.HasDecision(policyv1.ActionClass_ACTION_CLASS_AUTH) ||
		!st.Policy.HasDecision(policyv1.ActionClass_ACTION_CLASS_SECURE_INPUT) {
		t.Fatal("I3: PAYMENT/AUTH/SECURE_INPUT missing from audit chain")
	}
	_, err = st.Vault.GetTaskMappings(&commonv1.TaskRef{
		Tenant: &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US},
		TaskId: id, SessionId: id,
	})
	if err == nil {
		t.Fatal("I4: mappings still readable after teardown")
	}
}

func postChat(t *testing.T, st *Stack, text string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest("POST", st.HTTP.URL+"/v1/chat", bytes.NewBufferString(`{"text":`+jsonString(text)+`}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Clara-Demo", st.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("chat %d %s", resp.StatusCode, b)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func getJSON(t *testing.T, st *Stack, path string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest("GET", st.HTTP.URL+path, nil)
	req.Header.Set("X-Clara-Demo", st.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("%s %d %s", path, resp.StatusCode, b)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err, string(b))
	}
	return m
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
