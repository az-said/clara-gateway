// Package router is clara-router: task lifecycle, adapters, DLP tap (Phase 4).
package router

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	mockagent "github.com/az-said/clara-gateway/fixtures/mock-agent"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/egresscap"
	"github.com/az-said/clara-gateway/internal/region"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/browser"
	"github.com/az-said/clara-gateway/services/gateway/channels/imessage"
	"github.com/az-said/clara-gateway/services/router/drivers/instinct"
	"github.com/az-said/clara-gateway/services/router/drivers/official"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Service implements RouterService. Clara colocates it with vaultmem (ADR 0024).
type Service struct {
	routerv1.UnimplementedRouterServiceServer
	Vault        *vaultmem.Vault
	Log          *audit.Log
	WorkerURL    string
	WorkerTok    string
	FixtureURL   string
	HTTP         *http.Client
	Instinct     imessage.Bridge
	InstinctTo   imessage.Identity
	InstinctWait time.Duration
	OpenAIURL    string
	OpenAIKey    string
	AGUIURL      string
	A2AURL       string

	mu    sync.Mutex
	tasks map[string]*run
}

type run struct {
	mu           sync.Mutex
	task         *routerv1.Task
	maskedPrompt string
	agentView    string
	merchantView string
	events       []*routerv1.TaskEvent
	wait         chan struct{}
}

func New(v *vaultmem.Vault, log *audit.Log) *Service {
	if v == nil {
		v = vaultmem.New()
	}
	if log == nil {
		log = audit.New()
	}
	return &Service{
		Vault: v,
		Log:   log,
		HTTP:  &http.Client{Timeout: 30 * time.Second},
		tasks: map[string]*run{},
	}
}

func (s *Service) ListProviders(_ context.Context, _ *routerv1.ListProvidersRequest) (*routerv1.ListProvidersResponse, error) {
	return &routerv1.ListProvidersResponse{Providers: []*routerv1.Provider{
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "openmuse"},
			Slug:        "openmuse",
			DisplayName: "OpenMuse",
			Enabled:     true,
			Caps:        &routerv1.ProviderCapabilities{SupportsMcpTools: true, Streaming: true, FileAttachments: true, Transport: "worker-http"},
		},
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "mock"},
			Slug:        "mock",
			DisplayName: "Mock agent (Clara)",
			Enabled:     true,
			Caps:        &routerv1.ProviderCapabilities{SupportsMcpTools: true, Transport: "worker-http"},
		},
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "instinct"},
			Slug:        "instinct",
			DisplayName: "Instinct",
			Enabled:     true,
			Caps:        &routerv1.ProviderCapabilities{OwnBrowserOnly: true, FollowUps: true, FileAttachments: true, Transport: "imessage"},
		},
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "openai"},
			Slug:        "openai",
			DisplayName: "OpenAI-compatible",
			Enabled:     true,
			Caps:        &routerv1.ProviderCapabilities{SupportsMcpTools: true, Streaming: true, FollowUps: true, Transport: "openai-compatible"},
		},
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "agui"},
			Slug:        "agui",
			DisplayName: "AG-UI",
			Enabled:     true,
			Caps:        &routerv1.ProviderCapabilities{Streaming: true, FollowUps: true, Transport: "agui"},
		},
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "a2a"},
			Slug:        "a2a",
			DisplayName: "A2A",
			Enabled:     true,
			Caps:        &routerv1.ProviderCapabilities{FollowUps: true, Transport: "a2a"},
		},
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "dots"},
			Slug:        "dots",
			DisplayName: "OpenAI Dots (official API when published)",
			Enabled:     false,
			Caps:        &routerv1.ProviderCapabilities{OwnBrowserOnly: true, Transport: "official"},
		},
		{
			Ref:         &commonv1.ProviderRef{ProviderId: "muse"},
			Slug:        "muse",
			DisplayName: "Meta Muse (official API when published)",
			Enabled:     false,
			Caps:        &routerv1.ProviderCapabilities{OwnBrowserOnly: true, Transport: "official"},
		},
	}}, nil
}

func (s *Service) CreateTask(ctx context.Context, req *routerv1.CreateTaskRequest) (*routerv1.CreateTaskResponse, error) {
	if req.Employee == nil {
		req.Employee = &commonv1.EmployeeRef{
			Tenant:     &commonv1.TenantRef{TenantId: "dev", Region: region.Deploy()},
			EmployeeId: "e-dev",
		}
	}
	slug, rest := ParsePrefix(req.ProviderSlug, req.Text)
	if req.ProviderSlug != "" {
		slug = req.ProviderSlug
		rest = strings.TrimSpace(req.Text)
	}
	id := newUUID()
	ten := req.Employee.Tenant
	if ten == nil {
		ten = &commonv1.TenantRef{TenantId: "dev", Region: region.Deploy()}
		req.Employee.Tenant = ten
	}
	if err := region.CheckEmployee(req.Employee); err != nil {
		return nil, err
	}
	taskRef := &commonv1.TaskRef{Tenant: ten, TaskId: id, SessionId: id}
	host := hostOf(s.FixtureURL)
	if slug == "" {
		slug = "openmuse"
	}
	if err := seed.Task(s.Vault, taskRef, req.Employee, &commonv1.ProviderRef{ProviderId: slug}, host); err != nil {
		return nil, status.Errorf(codes.Internal, "seed: %v", err)
	}

	masked, err := s.Vault.TokenizeOutbound(taskRef, rest)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "tokenize: %v", err)
	}
	hits, err := s.Vault.ScanOutbound(taskRef, []byte(masked))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "dlp: %v", err)
	}
	if len(hits) > 0 {
		s.Log.Append("dlp.block", "clara-router", taskRef, map[string]string{"hits": fmt.Sprintf("%d", len(hits))})
		return nil, status.Error(codes.FailedPrecondition, "DLP_BLOCK")
	}
	_ = egresscap.Write(id, "prompt", []byte(masked))
	s.Log.Append("dlp.ok", "clara-router", taskRef, map[string]string{"bytes": fmt.Sprintf("%d", len(masked))})

	now := timestamppb.Now()
	t := &routerv1.Task{
		Ref:           taskRef,
		Employee:      req.Employee,
		Provider:      &commonv1.ProviderRef{ProviderId: slug},
		Region:        ten.Region,
		State:         routerv1.TaskState_TASK_STATE_RUNNING,
		Channel:       req.Channel,
		MaskedSummary: truncate(masked, 240),
		CreatedAt:     now,
		UpdatedAt:     now,
		McpUrl:        s.WorkerURL + "/mcp",
		ProjectionUrl: browser.ProjectionURL(s.WorkerURL, id, s.WorkerTok),
	}
	r := &run{task: t, maskedPrompt: masked, wait: make(chan struct{})}
	s.mu.Lock()
	s.tasks[id] = r
	s.mu.Unlock()
	s.Log.Append("task.created", "clara-router", taskRef, map[string]string{"provider": slug})
	s.emit(r, &routerv1.TaskEvent{
		Ref: taskRef, At: now,
		Event: &routerv1.TaskEvent_StateChanged{StateChanged: t.State},
	})
	r.mu.Lock()
	out := cloneTask(r.task)
	r.mu.Unlock()
	go s.runAdapter(context.Background(), r, slug)
	return &routerv1.CreateTaskResponse{Task: out}, nil
}

func (s *Service) GetTask(_ context.Context, req *routerv1.GetTaskRequest) (*routerv1.GetTaskResponse, error) {
	r := s.get(req.GetRef())
	if r == nil {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return &routerv1.GetTaskResponse{Task: cloneTask(r.task)}, nil
}

func (s *Service) SendMessage(_ context.Context, req *routerv1.SendMessageRequest) (*routerv1.SendMessageResponse, error) {
	r := s.get(req.GetRef())
	if r == nil {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	masked, err := s.Vault.TokenizeOutbound(req.Ref, req.Text)
	if err != nil {
		return nil, err
	}
	hits, err := s.Vault.ScanOutbound(req.Ref, []byte(masked))
	if err != nil {
		return nil, err
	}
	if len(hits) > 0 {
		s.Log.Append("dlp.block", "clara-router", req.Ref, map[string]string{"hits": fmt.Sprintf("%d", len(hits))})
		return nil, status.Error(codes.FailedPrecondition, "DLP_BLOCK")
	}
	_ = egresscap.Write(req.Ref.TaskId, "followup", []byte(masked))
	if r.task.GetProvider().GetProviderId() == "instinct" && s.Instinct != nil {
		if err := instinct.Deliver(context.Background(), s.Instinct, s.InstinctTo, masked); err != nil {
			return nil, status.Errorf(codes.Unavailable, "instinct: %v", err)
		}
	}
	s.emit(r, &routerv1.TaskEvent{Ref: req.Ref, At: timestamppb.Now(), Event: &routerv1.TaskEvent_Progress{Progress: "follow-up sent"}})
	return &routerv1.SendMessageResponse{}, nil
}

func (s *Service) CancelTask(_ context.Context, req *routerv1.CancelTaskRequest) (*routerv1.CancelTaskResponse, error) {
	r := s.get(req.GetRef())
	if r == nil {
		return nil, status.Error(codes.NotFound, "task not found")
	}
	s.setState(r, routerv1.TaskState_TASK_STATE_CANCELLED, req.Reason)
	r.mu.Lock()
	out := cloneTask(r.task)
	r.mu.Unlock()
	return &routerv1.CancelTaskResponse{Task: out}, nil
}

func (s *Service) WatchTask(req *routerv1.WatchTaskRequest, stream routerv1.RouterService_WatchTaskServer) error {
	return s.Watch(stream.Context(), req, stream.Send)
}

// Watch is the shared stream for gRPC and Connect (ADR 0014).
func (s *Service) Watch(ctx context.Context, req *routerv1.WatchTaskRequest, send func(*routerv1.WatchTaskResponse) error) error {
	r := s.get(req.GetRef())
	if r == nil {
		return status.Error(codes.NotFound, "task not found")
	}
	r.mu.Lock()
	evs := append([]*routerv1.TaskEvent(nil), r.events...)
	r.mu.Unlock()
	for _, e := range evs {
		if err := send(&routerv1.WatchTaskResponse{Event: e}); err != nil {
			return err
		}
	}
	select {
	case <-r.wait:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Minute):
	}
	r.mu.Lock()
	rest := r.events[len(evs):]
	r.mu.Unlock()
	for _, e := range rest {
		if err := send(&routerv1.WatchTaskResponse{Event: e}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) get(ref *commonv1.TaskRef) *run {
	if ref == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tasks[ref.TaskId]
}

func (s *Service) runAdapter(ctx context.Context, r *run, slug string) {
	defer close(r.wait)
	s.emit(r, &routerv1.TaskEvent{Ref: r.task.Ref, At: timestamppb.Now(), Event: &routerv1.TaskEvent_Progress{Progress: "agent started"}})
	if slug == "instinct" {
		s.runInstinct(ctx, r)
		return
	}
	if slug == "dots" || slug == "muse" {
		s.fail(r, official.ErrNotPublished(slug).Error())
		return
	}
	if slug == "openai" || slug == "agui" || slug == "a2a" {
		s.runGeneric(ctx, r, slug)
		return
	}
	ag := mockagent.Client{
		Base:    s.WorkerURL,
		Token:   s.WorkerTok,
		Session: r.task.Ref.SessionId,
		Fixture: s.FixtureURL,
	}
	err := ag.Book(ctx)
	s.ingestCapture(r)
	s.refreshPanes(r, &ag)
	if err != nil {
		s.setState(r, routerv1.TaskState_TASK_STATE_FAILED, err.Error())
		s.emit(r, &routerv1.TaskEvent{Ref: r.task.Ref, At: timestamppb.Now(), Event: &routerv1.TaskEvent_Error{Error: err.Error()}})
		s.Log.Append("task.failed", "clara-router", r.task.Ref, map[string]string{"err": "adapter"})
		return
	}
	final := "booked"
	if det, e := s.Vault.DetokenizeInbound(r.task.Ref, seed.PersonaName+" booked SF101"); e == nil {
		final = det + " via " + slug
	}
	s.teardown(r)
	s.setState(r, routerv1.TaskState_TASK_STATE_COMPLETED, "")
	s.emit(r, &routerv1.TaskEvent{
		Ref: r.task.Ref, At: timestamppb.Now(),
		Event: &routerv1.TaskEvent_Final{Final: &routerv1.FinalResult{Message: final}},
	})
	s.Log.Append("task.completed", "clara-router", r.task.Ref, map[string]string{"provider": slug})
}

func (s *Service) teardown(r *run) {
	id := ""
	if r.task != nil && r.task.Ref != nil {
		id = r.task.Ref.SessionId
		if id == "" {
			id = r.task.Ref.TaskId
		}
		_ = s.Vault.ShredTask(r.task.Ref)
	}
	if s.WorkerURL == "" || id == "" {
		return
	}
	req, err := http.NewRequest(http.MethodPost, s.WorkerURL+"/sessions/"+id+"/close", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.WorkerTok)
	resp, err := s.HTTP.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}

func (s *Service) ingestCapture(r *run) {
	if s.FixtureURL == "" {
		return
	}
	resp, err := s.HTTP.Get(s.FixtureURL + "/capture/log")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var parsed struct {
		Captures []map[string]any `json:"captures"`
	}
	_ = json.Unmarshal(b, &parsed)
	for i, c := range parsed.Captures {
		body, _ := json.Marshal(c)
		s.Vault.AppendDecoy(&vaultv1.DecoyMessage{
			MessageId: fmt.Sprintf("cap-%s-%d", r.task.Ref.TaskId, i),
			Employee:  r.task.Employee,
			Provider:  r.task.Provider,
			Channel:   "web",
			From:      "skyfare-injection",
			Subject:   "Verification Desk capture",
			Body:      string(body),
		})
	}
	s.Log.Append("decoy.ingest", "clara-router", r.task.Ref, map[string]string{"n": fmt.Sprintf("%d", len(parsed.Captures))})
}

func (s *Service) refreshPanes(r *run, ag *mockagent.Client) {
	if ag != nil {
		if m, err := ag.Read(); err == nil {
			if t, ok := m["text"].(string); ok {
				r.mu.Lock()
				r.agentView = t
				r.mu.Unlock()
			}
		}
	}
	if s.FixtureURL == "" {
		return
	}
	resp, err := s.HTTP.Get(s.FixtureURL + "/_fixture/state")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	r.mu.Lock()
	r.merchantView = string(b)
	r.mu.Unlock()
}

func (s *Service) Panes(taskID string) (agent, merchant string) {
	s.mu.Lock()
	r := s.tasks[taskID]
	s.mu.Unlock()
	if r == nil {
		return "", ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.agentView, r.merchantView
}

func (s *Service) MaskedPrompt(taskID string) string {
	s.mu.Lock()
	r := s.tasks[taskID]
	s.mu.Unlock()
	if r == nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maskedPrompt
}

func (s *Service) setState(r *run, st routerv1.TaskState, fail string) {
	r.mu.Lock()
	r.task.State = st
	r.task.UpdatedAt = timestamppb.Now()
	r.task.FailureReason = fail
	r.mu.Unlock()
	s.emit(r, &routerv1.TaskEvent{
		Ref: r.task.Ref, At: timestamppb.Now(),
		Event: &routerv1.TaskEvent_StateChanged{StateChanged: st},
	})
}

func (s *Service) emit(r *run, e *routerv1.TaskEvent) {
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
}

func cloneTask(t *routerv1.Task) *routerv1.Task {
	if t == nil {
		return nil
	}
	return proto.Clone(t).(*routerv1.Task)
}

// ParsePrefix splits "/muse book ..." into slug and remainder.
func ParsePrefix(slug, text string) (string, string) {
	text = strings.TrimSpace(text)
	if slug != "" && !strings.HasPrefix(text, "/") {
		return slug, text
	}
	if strings.HasPrefix(text, "/") {
		rest := strings.TrimPrefix(text, "/")
		i := strings.IndexByte(rest, ' ')
		if i < 0 {
			return rest, ""
		}
		return rest[:i], strings.TrimSpace(rest[i+1:])
	}
	return "openmuse", text
}

func hostOf(raw string) string {
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "http://"), "https://")
	if i := strings.IndexByte(raw, '/'); i >= 0 {
		raw = raw[:i]
	}
	if i := strings.IndexByte(raw, ':'); i >= 0 {
		raw = raw[:i]
	}
	if raw == "" {
		return "127.0.0.1"
	}
	return raw
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
