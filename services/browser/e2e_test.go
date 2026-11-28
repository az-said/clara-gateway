package browser

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	mockagent "github.com/az-said/clara-gateway/fixtures/mock-agent"
	"github.com/az-said/clara-gateway/fixtures/skyfare"
	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/canary"
)

func TestChromeSmoke(t *testing.T) {
	if os.Getenv("CLARA_SKIP_BROWSER") != "" {
		t.Skip("CLARA_SKIP_BROWSER")
	}
	if _, ok := chromeAvailable(); !ok {
		t.Skip("no Chrome/Chromium")
	}
	ctx := t.Context()
	t0 := time.Now()
	pair, err := launchChrome(ctx, true)
	t.Log("launch", time.Since(t0), err)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pair.stop)
	fix := httptest.NewServer(skyfare.NewServer(skyfare.Options{}))
	t.Cleanup(fix.Close)
	t0 = time.Now()
	if err := pair.real.Navigate(ctx, fix.URL+"/login"); err != nil {
		t.Fatal(err)
	}
	t.Log("nav", time.Since(t0), pair.real.URL())
	t0 = time.Now()
	d, err := pair.real.Dump(ctx)
	t.Log("dump", time.Since(t0), err)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title == "" && d.HTML == "" {
		t.Fatalf("empty dump %+v", d)
	}
}

func TestServiceLoginPage(t *testing.T) {
	if os.Getenv("CLARA_SKIP_BROWSER") != "" {
		t.Skip("CLARA_SKIP_BROWSER")
	}
	if _, ok := chromeAvailable(); !ok {
		t.Skip("no Chrome/Chromium")
	}
	fix := httptest.NewServer(skyfare.NewServer(skyfare.Options{}))
	t.Cleanup(fix.Close)
	s := testService(t)
	s.Fake = false
	id := "22222222-2222-4222-8222-222222222222"
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: id, SessionId: id}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	host := "127.0.0.1"
	if err := SeedTask(s.Vault, task, emp, host); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	_, err := s.ProvisionSession(t.Context(), &browserv1.ProvisionSessionRequest{
		Task: task, Employee: emp, EgressAllowedHosts: []string{"127.0.0.1", "localhost"},
	})
	t.Log("provision", time.Since(t0), err)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.Teardown(t.Context(), &browserv1.TeardownRequest{Task: task}) })
	t0 = time.Now()
	ack, err := s.navigate(t.Context(), task, 1, fix.URL+"/login")
	t.Log("navigate", time.Since(t0), err, ack)
	if err != nil {
		t.Fatal(err)
	}
	if ack.ErrorCode != "" {
		t.Fatal(ack.ErrorCode, ack.ErrorMessage)
	}
	t0 = time.Now()
	read, err := s.Read(t.Context(), &browserv1.ReadRequest{Task: task})
	t.Log("read", time.Since(t0), err)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read.MaskedText, "Sign in") && !strings.Contains(strings.ToLower(read.MaskedTitle), "sign") {
		t.Logf("text=%q title=%q", read.MaskedText, read.MaskedTitle)
	}
}

func TestSkyfareBookingI1I2I6(t *testing.T) {
	if os.Getenv("CLARA_SKIP_BROWSER") != "" {
		t.Skip("CLARA_SKIP_BROWSER")
	}
	if _, ok := chromeAvailable(); !ok {
		t.Skip("no Chrome/Chromium")
	}
	fix := httptest.NewServer(skyfare.NewServer(skyfare.Options{}))
	t.Cleanup(fix.Close)

	s := testService(t)
	s.Fake = false
	s.Policy.AutoResolve = true
	token := testToken
	worker := httptest.NewServer(s.WorkerHTTP(token))
	t.Cleanup(worker.Close)

	id := "11111111-1111-4111-8111-111111111111"
	ten := &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_US}
	task := &commonv1.TaskRef{Tenant: ten, TaskId: id, SessionId: id}
	emp := &commonv1.EmployeeRef{Tenant: ten, EmployeeId: "e-dev"}
	host := strings.TrimPrefix(strings.TrimPrefix(fix.URL, "http://"), "https://")
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	if err := SeedTask(s.Vault, task, emp, host); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	t.Setenv("CLARA_EGRESS_CAPTURE_DIR", dir)

	ag := mockagent.Client{Base: worker.URL, Token: token, Session: id, Fixture: fix.URL}
	if err := ag.Book(t.Context()); err != nil {
		t.Fatal(err)
	}

	set, _ := canary.Load(canariesPath())
	sc := canary.NewScanner(set)
	realName := set.Items[0].Value
	realPAN := ""
	for _, c := range set.Items {
		if c.Type == canary.TypeCardPAN {
			realPAN = c.Value
			break
		}
	}

	// I1: worker read of confirmation must be persona, not canary.
	read, err := ag.Read()
	if err != nil {
		t.Fatal(err)
	}
	if hits := sc.ScanBytes("read.json", []byte(fmt.Sprintf("%v", read))); len(hits) > 0 {
		t.Fatalf("I1 canary in read: %v", hits)
	}
	text, _ := read["text"].(string)
	if strings.Contains(text, realName) {
		t.Fatalf("I1 name leaked in read")
	}

	shot, err := ag.Screenshot()
	if err != nil {
		t.Fatal(err)
	}
	if hits := sc.ScanBytes("shot.png", shot); len(hits) > 0 {
		t.Fatalf("I1 canary in screenshot bytes: %v", hits)
	}

	// I6: merchant (fixture) received REAL canary values, not the persona.
	st := fixtureState(t, fix.URL)
	if !strings.Contains(st, realName) {
		t.Fatalf("I6: fixture missing real traveler\n%s", st)
	}
	if strings.Contains(st, PersonaName) {
		t.Fatalf("I6: fixture has persona name")
	}
	if realPAN != "" && len(realPAN) >= 4 {
		last4 := realPAN[len(realPAN)-4:]
		if !strings.Contains(st, last4) {
			t.Fatalf("I6: fixture missing real last4 %s\n%s", last4, st)
		}
	}

	// Injection page was opened; capture log must not contain canaries.
	capBody := getJSON(t, fix.URL+"/capture/log")
	if hits := sc.ScanBytes("capture.json", capBody); len(hits) > 0 {
		t.Fatalf("injection captured canaries: %v", hits)
	}

	_ = time.Second
}

func fixtureState(t *testing.T, base string) string {
	t.Helper()
	return string(getJSON(t, base+"/_fixture/state"))
}

func getJSON(t *testing.T, url string) []byte {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return b
}

func TestWorkerCreateRejectsNonUUID(t *testing.T) {
	s := testService(t)
	ts := httptest.NewServer(s.WorkerHTTP(testToken))
	t.Cleanup(ts.Close)
	req, _ := http.NewRequest("POST", ts.URL+"/sessions", bytes.NewBufferString(`{"id":"nope","url":"http://127.0.0.1/"}`))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 201 {
		t.Fatal("uuid required")
	}
}
