package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/gen/go/clara/router/v1/routerv1connect"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/ratelimit"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/router"
)

func TestConnectListProviders(t *testing.T) {
	rt := router.New(vaultmem.New(), audit.New())
	s := New(rt, vaultmem.New(), audit.New())
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	client := routerv1connect.NewRouterServiceClient(http.DefaultClient, ts.URL, connect.WithGRPC())
	req := connect.NewRequest(&routerv1.ListProvidersRequest{
		Tenant: &commonv1.TenantRef{TenantId: "dev"},
	})
	req.Header().Set("X-Clara-Demo", s.Token)
	resp, err := client.ListProviders(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Msg.Providers) == 0 {
		t.Fatal("expected providers")
	}
	found := false
	for _, p := range resp.Msg.Providers {
		if p.Slug == "mock" && p.Enabled {
			found = true
		}
	}
	if !found {
		t.Fatalf("mock missing: %+v", resp.Msg.Providers)
	}
}

func TestConnectJSONListProviders(t *testing.T) {
	rt := router.New(vaultmem.New(), audit.New())
	s := New(rt, vaultmem.New(), audit.New())
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	client := routerv1connect.NewRouterServiceClient(http.DefaultClient, ts.URL)
	req := connect.NewRequest(&routerv1.ListProvidersRequest{})
	req.Header().Set("X-Clara-Demo", s.Token)
	resp, err := client.ListProviders(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Msg.GetProviders()) < 3 {
		t.Fatalf("got %d", len(resp.Msg.GetProviders()))
	}
}

func TestConnectWatchAndCancel(t *testing.T) {
	rt := router.New(vaultmem.New(), audit.New())
	s := New(rt, vaultmem.New(), audit.New())
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	client := routerv1connect.NewRouterServiceClient(http.DefaultClient, ts.URL)

	created, err := client.CreateTask(context.Background(), withDemo(s, connect.NewRequest(&routerv1.CreateTaskRequest{Text: "/dots book"})))
	if err != nil {
		t.Fatal(err)
	}
	id := created.Msg.Task.Ref.TaskId
	stream, err := client.WatchTask(context.Background(), withDemo(s, connect.NewRequest(&routerv1.WatchTaskRequest{
		Ref: &commonv1.TaskRef{TaskId: id},
	})))
	if err != nil {
		t.Fatal(err)
	}
	sawFail := false
	for stream.Receive() {
		ev := stream.Msg().GetEvent()
		if ev.GetError() != "" && strings.Contains(ev.GetError(), "not published") {
			sawFail = true
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	if !sawFail {
		t.Fatal("expected official fail-closed error on watch")
	}

	hang, err := client.CreateTask(context.Background(), withDemo(s, connect.NewRequest(&routerv1.CreateTaskRequest{Text: "/openai hang"})))
	if err != nil {
		t.Fatal(err)
	}
	out, err := client.CancelTask(context.Background(), withDemo(s, connect.NewRequest(&routerv1.CancelTaskRequest{
		Ref:    hang.Msg.Task.Ref,
		Reason: "stop",
	})))
	if err != nil {
		t.Fatal(err)
	}
	if out.Msg.Task.State != routerv1.TaskState_TASK_STATE_CANCELLED {
		t.Fatalf("%v", out.Msg.Task.State)
	}
}

func TestRESTCancel(t *testing.T) {
	rt := router.New(vaultmem.New(), audit.New())
	s := New(rt, vaultmem.New(), audit.New())
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	client := routerv1connect.NewRouterServiceClient(http.DefaultClient, ts.URL)
	created, err := client.CreateTask(context.Background(), withDemo(s, connect.NewRequest(&routerv1.CreateTaskRequest{Text: "/openai hang"})))
	if err != nil {
		t.Fatal(err)
	}
	id := created.Msg.Task.Ref.TaskId
	req, _ := http.NewRequest("POST", ts.URL+"/v1/tasks/"+id+"/cancel", strings.NewReader(`{"reason":"rest"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Clara-Demo", s.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestChatRateLimit(t *testing.T) {
	rt := router.New(vaultmem.New(), audit.New())
	s := New(rt, vaultmem.New(), audit.New())
	s.Limit = ratelimit.New(1, time.Minute)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	post := func() *http.Response {
		req, _ := http.NewRequest("POST", ts.URL+"/v1/chat", strings.NewReader(`{"text":"/mock ping"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Clara-Demo", s.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	first := post()
	first.Body.Close()
	if first.StatusCode != 200 {
		t.Fatalf("first %d", first.StatusCode)
	}
	second := post()
	second.Body.Close()
	if second.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second %d", second.StatusCode)
	}
}

func withDemo[T any](s *Server, req *connect.Request[T]) *connect.Request[T] {
	req.Header().Set("X-Clara-Demo", s.Token)
	return req
}
