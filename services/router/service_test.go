package router

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestListProvidersOfficialDisabled(t *testing.T) {
	s := New(vaultmem.New(), audit.New())
	resp, err := s.ListProviders(context.Background(), &routerv1.ListProvidersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, p := range resp.Providers {
		got[p.Slug] = p.Enabled
	}
	if !got["mock"] || !got["openai"] {
		t.Fatalf("%v", got)
	}
	if got["dots"] || got["muse"] {
		t.Fatal("official APIs must be disabled until published")
	}
}

func TestParsePrefixCases(t *testing.T) {
	slug, rest := ParsePrefix("", "/instinct book SF101")
	if slug != "instinct" || rest != "book SF101" {
		t.Fatalf("%s %q", slug, rest)
	}
	slug, rest = ParsePrefix("openai", "no slash")
	if slug != "openai" || rest != "no slash" {
		t.Fatalf("%s %q", slug, rest)
	}
	slug, rest = ParsePrefix("", "book without prefix")
	if slug != "openmuse" {
		t.Fatalf("%s", slug)
	}
}

func TestCreateTaskDefaultsToDeployRegion(t *testing.T) {
	t.Setenv("CLARA_REGION", "eu")
	s := New(vaultmem.New(), audit.New())
	resp, err := s.CreateTask(context.Background(), &routerv1.CreateTaskRequest{Text: "/dots ping"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Task.Region != commonv1.Region_REGION_EU {
		t.Fatalf("got %v", resp.Task.Region)
	}
}

func TestCreateTaskRejectsRegionMismatch(t *testing.T) {
	t.Setenv("CLARA_REGION", "us")
	s := New(vaultmem.New(), audit.New())
	_, err := s.CreateTask(context.Background(), &routerv1.CreateTaskRequest{
		Employee: &commonv1.EmployeeRef{
			Tenant:     &commonv1.TenantRef{TenantId: "dev", Region: commonv1.Region_REGION_EU},
			EmployeeId: "e-dev",
		},
		Text: "/mock ping",
	})
	if err == nil {
		t.Fatal("expected region mismatch")
	}
	st, _ := status.FromError(err)
	if st.Code() != codes.FailedPrecondition {
		t.Fatalf("code %v", st.Code())
	}
}

func TestOfficialSlugsFailClosed(t *testing.T) {
	s := New(vaultmem.New(), audit.New())
	resp, err := s.CreateTask(context.Background(), &routerv1.CreateTaskRequest{Text: "/dots book SF101"})
	if err != nil {
		t.Fatal(err)
	}
	task := waitState(t, s, resp.Task.Ref.TaskId, routerv1.TaskState_TASK_STATE_FAILED)
	if !strings.Contains(task.FailureReason, "not published") {
		t.Fatalf("%q", task.FailureReason)
	}
}

func TestCreateTaskTokenizesThenOpenAICompletes(t *testing.T) {
	realName := mustCanaryName(t)
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cmpl-1",
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": "DONE: booked for " + seed.PersonaName}},
			},
		})
	}))
	t.Cleanup(srv.Close)
	s := New(vaultmem.New(), audit.New())
	s.OpenAIURL = srv.URL
	resp, err := s.CreateTask(context.Background(), &routerv1.CreateTaskRequest{
		Text: "/openai book SF101 for " + realName,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(resp.Task.MaskedSummary, realName) {
		t.Fatal("I1: real name in masked summary")
	}
	if !strings.Contains(resp.Task.MaskedSummary, seed.PersonaName) {
		t.Fatalf("persona missing: %q", resp.Task.MaskedSummary)
	}
	waitState(t, s, resp.Task.Ref.TaskId, routerv1.TaskState_TASK_STATE_COMPLETED)
	if strings.Contains(string(body), realName) {
		t.Fatal("I1: real name reached openai adapter")
	}
	if !strings.Contains(string(body), seed.PersonaName) {
		t.Fatal("persona missing from openai body")
	}
}

func TestCancelTask(t *testing.T) {
	s := New(vaultmem.New(), audit.New())
	s.OpenAIURL = "http://127.0.0.1:1"
	resp, err := s.CreateTask(context.Background(), &routerv1.CreateTaskRequest{Text: "/openai hang"})
	if err != nil {
		t.Fatal(err)
	}
	id := resp.Task.Ref.TaskId
	out, err := s.CancelTask(context.Background(), &routerv1.CancelTaskRequest{
		Ref:    &commonv1.TaskRef{TaskId: id},
		Reason: "employee stop",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Task.State != routerv1.TaskState_TASK_STATE_CANCELLED {
		t.Fatalf("%v", out.Task.State)
	}
}

func TestGetTaskMissing(t *testing.T) {
	s := New(vaultmem.New(), audit.New())
	if _, err := s.GetTask(context.Background(), &routerv1.GetTaskRequest{
		Ref: &commonv1.TaskRef{TaskId: "nope"},
	}); err == nil {
		t.Fatal("expected not found")
	}
}

func waitState(t *testing.T, s *Service, id string, want routerv1.TaskState) *routerv1.Task {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var last *routerv1.Task
	for time.Now().Before(deadline) {
		resp, err := s.GetTask(context.Background(), &routerv1.GetTaskRequest{
			Ref: &commonv1.TaskRef{TaskId: id},
		})
		if err == nil {
			last = resp.Task
			if resp.Task.State == want {
				return resp.Task
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s last=%v", want, last)
	return nil
}

func mustCanaryName(t *testing.T) string {
	t.Helper()
	set, err := canary.Load(seed.CanariesPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range set.Items {
		if c.Type == canary.TypePersonName {
			return c.Value
		}
	}
	t.Fatal("no name canary")
	return ""
}
