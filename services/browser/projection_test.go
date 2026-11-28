package browser

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/seed"
)

func TestProjectionTokenAndStream(t *testing.T) {
	s := testService(t)
	ts := httptest.NewServer(s.WorkerHTTP(testToken))
	t.Cleanup(ts.Close)
	id := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: id, SessionId: id}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/sessions", bytes.NewBufferString(`{"id":"`+id+`","url":"http://127.0.0.1/"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("create %d", resp.StatusCode)
	}

	tok := CapToken(testToken, id)
	bad, err := http.Get(ts.URL + "/s/" + id + "?t=nope")
	if err != nil {
		t.Fatal(err)
	}
	bad.Body.Close()
	if bad.StatusCode != 401 {
		t.Fatalf("want 401 got %d", bad.StatusCode)
	}
	page, err := http.Get(ts.URL + "/s/" + id + "?t=" + tok)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(page.Body)
	page.Body.Close()
	if page.StatusCode != 200 {
		t.Fatalf("viewer %d", page.StatusCode)
	}
	if !strings.Contains(string(b), "EventSource") {
		t.Fatalf("viewer missing stream client")
	}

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
	ss, err := s.lookupByWorkerID(id)
	if err != nil {
		t.Fatal(err)
	}
	fp := ss.page.(*fakePage)
	fp.mu.Lock()
	fp.html = "<html><body>" + realName + "</body></html>"
	fp.mu.Unlock()

	stream, err := http.Get(ts.URL + "/s/" + id + "/stream?t=" + tok)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Body.Close() })
	frame := readSSE(t, stream.Body)
	html, _ := frame["html"].(string)
	if strings.Contains(html, realName) {
		t.Fatal("I1: canary in projection stream")
	}
	if !strings.Contains(html, seed.PersonaName) {
		t.Fatalf("expected persona in frame, got %q", html)
	}
	if hits := canary.NewScanner(set).ScanBytes("projection", []byte(html)); len(hits) > 0 {
		t.Fatalf("canary in frame: %v", hits)
	}
}

func TestProjectionActionToFrameLatency(t *testing.T) {
	s := testService(t)
	ts := httptest.NewServer(s.WorkerHTTP(testToken))
	t.Cleanup(ts.Close)
	id := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: id, SessionId: id}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	if err := SeedTask(s.Vault, task, emp, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/sessions", bytes.NewBufferString(`{"id":"`+id+`","url":"http://127.0.0.1/"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	tok := CapToken(testToken, id)
	stream, err := http.Get(ts.URL + "/s/" + id + "/stream?t=" + tok)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Body.Close() })
	_ = readSSE(t, stream.Body)

	start := time.Now()
	in, _ := http.NewRequest("POST", ts.URL+"/s/"+id+"/input?t="+tok, bytes.NewBufferString(`{"type":"click","x":12,"y":12,"seq":2}`))
	in.Header.Set("Content-Type", "application/json")
	ir, err := http.DefaultClient.Do(in)
	if err != nil {
		t.Fatal(err)
	}
	ir.Body.Close()
	if ir.StatusCode != 200 {
		t.Fatalf("input %d", ir.StatusCode)
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		fr := readSSE(t, stream.Body)
		html, _ := fr["html"].(string)
		if strings.Contains(html, "clicked") {
			if d := time.Since(start); d > 500*time.Millisecond {
				t.Fatalf("action→frame %s exceeds 500ms web-projection budget", d)
			}
			return
		}
	}
	t.Fatal("no clicked frame within 500ms")
}

func readSSE(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	br := bufio.NewReader(r)
	var data string
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "data:") {
			data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
		if line == "\n" && data != "" {
			var m map[string]any
			if err := json.Unmarshal([]byte(data), &m); err != nil {
				t.Fatal(err)
			}
			return m
		}
	}
}
