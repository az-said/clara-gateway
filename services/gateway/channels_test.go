package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/gateway/channels/whatsapp"
	"github.com/az-said/clara-gateway/services/router"
)

func TestWhatsAppVerifyAndUnknownSender(t *testing.T) {
	rt := router.New(vaultmem.New(), audit.New())
	s := New(rt, vaultmem.New(), audit.New())
	s.Policy = policyeval.New()
	s.WA = whatsapp.New("1", "tok", "verify-me")
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	resp, err := http.Get(ts.URL + "/v1/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=verify-me&hub.challenge=abc")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "abc" {
		t.Fatalf("challenge %q", b)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/v1/whatsapp/webhook", bytes.NewBufferString(`{"entry":[{"changes":[{"value":{"messages":[{"from":"15555550999","text":{"body":"hi"}}]}}]}]}`))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("unknown sender %d", resp.StatusCode)
	}
}

func TestEnrollAndApprovalsEmpty(t *testing.T) {
	s := New(router.New(vaultmem.New(), audit.New()), vaultmem.New(), audit.New())
	s.Policy = policyeval.New()
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	req, _ := http.NewRequest("POST", ts.URL+"/v1/enroll", bytes.NewBufferString(`{"channel":"whatsapp","address":"+15555550100","employee_id":"e-dev"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Clara-Demo", s.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(string(b))
	}
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	if out["signature"] == "" {
		t.Fatal(out)
	}
	req, _ = http.NewRequest("GET", ts.URL+"/v1/approvals", nil)
	req.Header.Set("X-Clara-Demo", s.Token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
}
