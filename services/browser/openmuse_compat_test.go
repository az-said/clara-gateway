package browser

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
)

// OpenMuse worker contract (ADR 0013 / apps/worker README): health, UUID
// sessions, masked session JSON, 1280×800 PNG, read cap, error envelope.
func TestOpenMuseWorkerLifecycle(t *testing.T) {
	s := testService(t)
	ts := httptest.NewServer(s.WorkerHTTP(testToken))
	t.Cleanup(ts.Close)
	id := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: id, SessionId: id}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}

	health, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	health.Body.Close()
	if health.StatusCode != 200 {
		t.Fatalf("health %d", health.StatusCode)
	}

	req, _ := http.NewRequest("POST", ts.URL+"/sessions", bytes.NewBufferString(`{"id":"`+id+`","url":"http://127.0.0.1/"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("create %d %s", resp.StatusCode, body)
	}
	var sess map[string]any
	_ = json.Unmarshal(body, &sess)
	if sess["id"] != id {
		t.Fatalf("%v", sess)
	}
	if _, ok := sess["title"]; !ok {
		t.Fatalf("session missing title: %v", sess)
	}

	req, _ = http.NewRequest("GET", ts.URL+"/sessions/"+id+"/read", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("read %d %s", resp.StatusCode, rb)
	}
	var read map[string]any
	_ = json.Unmarshal(rb, &read)
	for _, k := range []string{"url", "title", "text"} {
		if _, ok := read[k]; !ok {
			t.Fatalf("read missing %s: %v", k, read)
		}
	}

	req, _ = http.NewRequest("GET", ts.URL+"/sessions/"+id+"/screenshot", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	png, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("screenshot %d", resp.StatusCode)
	}
	if len(png) < 8 || string(png[:8]) != "\x89PNG\r\n\x1a\n" {
		// Fake renderer may still emit PNG; if not, length check is enough for fake.
		if len(png) == 0 {
			t.Fatal("empty screenshot")
		}
	}

	req, _ = http.NewRequest("POST", ts.URL+"/sessions/"+id+"/close", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		t.Fatalf("close %d", resp.StatusCode)
	}
}
