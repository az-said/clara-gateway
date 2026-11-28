package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	"github.com/az-said/clara-gateway/internal/agentauth"
	"github.com/az-said/clara-gateway/internal/allowlist"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/dlp"
	"github.com/az-said/clara-gateway/internal/egresscap"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"github.com/az-said/clara-gateway/internal/swap"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	readCap      = 100_000
	maxPDF       = 10 << 20
	maxSessions  = 3
	defaultIdleS = 30 * 60
	screenshotW  = 1280
	screenshotH  = 800
)

// Service is clara-browser (spec §7).
type Service struct {
	browserv1.UnimplementedBrowserServiceServer
	Vault    *vaultmem.Vault
	Policy   *policyeval.Engine
	Scanner  *canary.Scanner
	Fake     bool // tests: no Chromium
	AgentKey *agentauth.Key
	// AgentKeyErr is a misconfigured identity profile (ADR 0039). While set,
	// every navigate fails closed with AGENT_IDENTITY.
	AgentKeyErr error

	mu       sync.Mutex
	sessions map[string]*sess
	seq      uint64
}

type sess struct {
	mu        sync.Mutex
	task      *commonv1.TaskRef
	employee  *commonv1.EmployeeRef
	provider  *commonv1.ProviderRef
	state     browserv1.SessionState
	allow     *allowlist.List
	page      Page
	proj      Projector
	stop      func()
	lastSeq   uint64
	applied   map[uint64]struct{}
	heldSeq   uint64
	heldAct   *browserv1.Action
	snapVer   uint64
	updated   time.Time
	degraded  []string
	takeover  bool
	downloads []storedDL
	typeBuf   string
	nextSeq   uint64
	workerID  string
	status    string // active/closed/error for worker JSON
	otpSource string // fixture base URL for tests
	idleEvery time.Duration
	frameSubs []chan *browserv1.MaskedDomFrame
}

type storedDL struct {
	meta   *browserv1.DownloadMeta
	masked []byte
	realID string
}

func New(v *vaultmem.Vault, p *policyeval.Engine, sc *canary.Scanner) *Service {
	k, err := agentauth.FromEnv()
	return &Service{Vault: v, Policy: p, Scanner: sc, sessions: map[string]*sess{}, AgentKey: k, AgentKeyErr: err}
}

func sid(t *commonv1.TaskRef) string {
	if t == nil {
		return ""
	}
	if t.SessionId != "" {
		return t.SessionId
	}
	return t.TaskId
}

func (s *Service) get(t *commonv1.TaskRef) (*sess, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss := s.sessions[sid(t)]
	if ss == nil {
		return nil, status.Error(codes.NotFound, "SESSION_CLOSED")
	}
	return ss, nil
}

func (s *Service) ProvisionSession(ctx context.Context, req *browserv1.ProvisionSessionRequest) (*browserv1.ProvisionSessionResponse, error) {
	if req.Task == nil || req.Task.TaskId == "" {
		return nil, status.Error(codes.InvalidArgument, "task required")
	}
	s.mu.Lock()
	active := 0
	for _, x := range s.sessions {
		if x.status == "active" {
			active++
		}
	}
	if active >= maxSessions {
		s.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "SESSION_LIMIT")
	}
	s.mu.Unlock()

	if _, err := s.Vault.GetTaskMappings(req.Task); err != nil {
		_, _, _ = s.Vault.CreateTaskKeys(req.Task, req.Employee, req.Provider)
	}
	hosts := req.EgressAllowedHosts
	ss := &sess{
		task:     req.Task,
		employee: req.Employee,
		provider: req.Provider,
		state:    browserv1.SessionState_SESSION_STATE_WARM,
		allow:    allowlist.New(hosts),
		applied:  map[uint64]struct{}{},
		updated:  time.Now(),
		status:   "active",
		workerID: sid(req.Task),
	}
	if s.Fake {
		ss.page = newFakePage("about:blank")
		ss.proj = &fakeProj{}
		ss.stop = func() {}
	} else {
		pair, err := launchChrome(ctx, true)
		if err != nil {
			return nil, status.Error(codes.Unavailable, err.Error())
		}
		ss.page = pair.real
		ss.proj = pair.proj
		ss.stop = pair.stop
	}
	s.mu.Lock()
	s.sessions[sid(req.Task)] = ss
	s.mu.Unlock()
	return &browserv1.ProvisionSessionResponse{Session: ss.proto()}, nil
}

func (s *Service) AttachAgent(_ context.Context, req *browserv1.AttachAgentRequest) (*browserv1.AttachAgentResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	ss.state = browserv1.SessionState_SESSION_STATE_ATTACHED
	ss.updated = time.Now()
	ss.mu.Unlock()
	return &browserv1.AttachAgentResponse{Session: ss.proto()}, nil
}

func (s *Service) GetSession(_ context.Context, req *browserv1.GetSessionRequest) (*browserv1.GetSessionResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	return &browserv1.GetSessionResponse{Session: ss.proto()}, nil
}

func (s *Service) Teardown(_ context.Context, req *browserv1.TeardownRequest) (*browserv1.TeardownResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	ss.state = browserv1.SessionState_SESSION_STATE_TEARDOWN
	ss.status = "closed"
	if ss.page != nil {
		ss.page.Close()
	}
	if ss.proj != nil {
		ss.proj.Close()
	}
	if ss.stop != nil {
		ss.stop()
	}
	ss.mu.Unlock()
	_ = s.Vault.ShredTask(req.Task)
	return &browserv1.TeardownResponse{Audit: &commonv1.AuditRef{AuditPartition: "mem"}}, nil
}

func (s *Service) Takeover(_ context.Context, req *browserv1.TakeoverRequest) (*browserv1.TakeoverResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	ss.takeover = req.Start
	ss.updated = time.Now()
	ss.mu.Unlock()
	return &browserv1.TakeoverResponse{Session: ss.proto()}, nil
}

func (s *Service) Navigate(ctx context.Context, req *browserv1.NavigateRequest) (*browserv1.NavigateResponse, error) {
	ack, err := s.navigate(ctx, req.Task, req.Seq, req.Url)
	if err != nil {
		return nil, err
	}
	return &browserv1.NavigateResponse{Ack: ack}, nil
}

func (s *Service) navigate(ctx context.Context, task *commonv1.TaskRef, seq uint64, raw string) (*browserv1.ActionAck, error) {
	ss, err := s.get(task)
	if err != nil {
		return nil, err
	}
	maps := s.mappings(task)
	url := swap.Replace(raw, maps, swap.Detokenize)
	ok, code := ss.allow.AllowsURL(url)
	if !ok {
		return &browserv1.ActionAck{Seq: seq, ErrorCode: code, ErrorMessage: "url not on task allowlist", State: ss.state}, nil
	}
	ev := s.Policy.Evaluate(&policyv1.EvaluateRequest{
		Task: task, Employee: ss.employee, ActionSeq: seq,
		Class: policyv1.ActionClass_ACTION_CLASS_NAVIGATE, DestinationUrl: url,
		Page: &policyv1.PageContext{Url: url},
	})
	if ev.Decision == policyv1.Decision_DECISION_DENY {
		return &browserv1.ActionAck{Seq: seq, ErrorCode: "BLOCKED_URL", ErrorMessage: ev.Reason}, nil
	}
	if err := s.signFor(ss, agentauth.Browse, url); err != nil {
		return &browserv1.ActionAck{Seq: seq, ErrorCode: "AGENT_IDENTITY", ErrorMessage: err.Error(), State: ss.state}, nil
	}
	if err := ss.page.Navigate(ctx, url); err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	s.afterNav(ctx, ss)
	ss.mu.Lock()
	ss.state = browserv1.SessionState_SESSION_STATE_WORKING
	ss.markApplied(seq)
	ss.mu.Unlock()
	s.pushFrame(ss)
	return ss.ack(seq, true, false), nil
}

// signFor attaches the merchant-facing signature for the next request
// (ADR 0039). No fallback: a broken profile or signing error stops the request.
func (s *Service) signFor(ss *sess, in agentauth.Intent, url string) error {
	if s.AgentKeyErr != nil {
		return s.AgentKeyErr
	}
	if s.AgentKey == nil || ss.page == nil {
		return nil
	}
	h, err := s.AgentKey.Sign(in, url, time.Now())
	if err != nil {
		return err
	}
	ss.page.SetExtraHeaders(h)
	return nil
}

func (s *Service) afterNav(ctx context.Context, ss *sess) {
	d, err := ss.page.Dump(ctx)
	if err != nil || d == nil {
		return
	}
	if d.Login {
		if cred, err := s.Vault.GetCredential(ss.employee, allowlist.HostOf(d.URL), "", ""); err == nil && cred != nil {
			ev := s.Policy.Evaluate(&policyv1.EvaluateRequest{
				Task: ss.task, Employee: ss.employee,
				Class: policyv1.ActionClass_ACTION_CLASS_AUTH,
				Page:  &policyv1.PageContext{Url: d.URL, LooksLikeLogin: true, TargetLabel: "vault autofill"},
			})
			if ev.Decision == policyv1.Decision_DECISION_ALLOW {
				_ = ss.page.Fill(ctx, "#username", cred.Username)
				_ = ss.page.Fill(ctx, "#password", cred.Password)
			}
		}
	}
}

func (s *Service) mappings(task *commonv1.TaskRef) []*commonv1.MappingEntry {
	m, err := s.Vault.GetTaskMappings(task)
	if err != nil {
		return nil
	}
	return swap.AllMappings(m.PersonaEntries, m.TaskEntries)
}

func (s *Service) keys(task *commonv1.TaskRef) []byte {
	m, err := s.Vault.GetTaskMappings(task)
	if err != nil || m.Keys == nil {
		return nil
	}
	return m.Keys.TaskKey
}

func (s *Service) Snapshot(ctx context.Context, req *browserv1.SnapshotRequest) (*browserv1.SnapshotResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	d, err := ss.page.Dump(ctx)
	if err != nil {
		return nil, err
	}
	maps := s.mappings(req.Task)
	maskedURL := swap.Replace(d.URL, maps, swap.Tokenize)
	maskedTitle := swap.Replace(d.Title, maps, swap.Tokenize)
	root := &browserv1.A11YNode{Ref: "root", Role: "document", Name: maskedTitle}
	for _, n := range d.Nodes {
		name := swap.Replace(n.Name, maps, swap.Tokenize)
		val := swap.Replace(n.Value, maps, swap.Tokenize)
		root.Children = append(root.Children, &browserv1.A11YNode{
			Ref: n.Ref, Role: n.Role, Name: name, Value: val,
			Box: &browserv1.Rect{X: int32(n.Box.X), Y: int32(n.Box.Y), Width: int32(n.Box.W), Height: int32(n.Box.H)},
		})
	}
	ss.mu.Lock()
	ss.snapVer++
	ver := ss.snapVer
	degraded := d.Canvas
	if d.Canvas {
		ss.degraded = []string{"canvas"}
	}
	ss.mu.Unlock()
	payload, _ := json.Marshal(map[string]any{"url": maskedURL, "title": maskedTitle, "nodes": len(root.Children)})
	s.guard(req.Task, "snapshot", payload, maps)
	return &browserv1.SnapshotResponse{
		SnapshotVersion: ver, MaskedUrl: maskedURL, MaskedTitle: maskedTitle, Root: root, Degraded: degraded,
	}, nil
}

func (s *Service) Read(ctx context.Context, req *browserv1.ReadRequest) (*browserv1.ReadResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	d, err := ss.page.Dump(ctx)
	if err != nil {
		return nil, err
	}
	maps := s.mappings(req.Task)
	text := swap.Replace(d.Text, maps, swap.Tokenize)
	max := int(req.MaxChars)
	if max <= 0 || max > readCap {
		max = readCap
	}
	trunc := false
	if len(text) > max {
		text = text[:max]
		trunc = true
	}
	url := swap.Replace(d.URL, maps, swap.Tokenize)
	title := swap.Replace(d.Title, maps, swap.Tokenize)
	body, _ := json.Marshal(map[string]any{"url": url, "title": title, "text": text, "truncated": trunc})
	if err := s.guard(req.Task, "read", body, maps); err != nil {
		return nil, err
	}
	return &browserv1.ReadResponse{MaskedUrl: url, MaskedTitle: title, MaskedText: text, Truncated: trunc}, nil
}

func (s *Service) Screenshot(ctx context.Context, req *browserv1.ScreenshotRequest) (*browserv1.ScreenshotResponse, error) {
	ss, err := s.get(req.Task)
	if err != nil {
		return nil, err
	}
	w, h := int(req.Width), int(req.Height)
	if w <= 0 {
		w = screenshotW
	}
	if h <= 0 {
		h = screenshotH
	}
	html, err := ss.page.HTML(ctx)
	if err != nil {
		return nil, err
	}
	maps := s.mappings(req.Task)
	masked := swap.Replace(html, maps, swap.Tokenize)
	if err := s.guard(req.Task, "screenshot-html", []byte(masked), maps); err != nil {
		return nil, err
	}
	if err := ss.proj.SetHTML(ctx, masked); err != nil {
		return nil, err
	}
	png, err := ss.proj.Screenshot(ctx, w, h)
	if err != nil {
		return nil, err
	}
	checked := true
	if s.Scanner != nil {
		if hits := s.Scanner.ScanBytes("screenshot.png", png); len(hits) > 0 {
			return nil, status.Error(codes.FailedPrecondition, "I1: canary in screenshot")
		}
	}
	ss.mu.Lock()
	ss.snapVer++
	ver := ss.snapVer
	ss.mu.Unlock()
	_ = egresscap.Write(sid(req.Task), "screenshot-png", png[:min(len(png), 64)])
	return &browserv1.ScreenshotResponse{SnapshotVersion: ver, Png: png, OcrChecked: checked}, nil
}

func (s *Service) guard(task *commonv1.TaskRef, surface string, payload []byte, maps []*commonv1.MappingEntry) error {
	_ = egresscap.Write(sid(task), surface, payload)
	if s.Scanner != nil {
		if hits := s.Scanner.ScanBytes(surface, payload); len(hits) > 0 {
			log.Printf("I1 canary on %s: %v", surface, hits[0])
			return status.Error(codes.FailedPrecondition, "I1: canary in agent payload")
		}
	}
	if swap.ContainsReal(string(payload), maps) {
		return status.Error(codes.FailedPrecondition, "I1: real variant in agent payload")
	}
	key := s.keys(task)
	if len(key) > 0 {
		var digests [][]byte
		for _, e := range maps {
			for _, v := range e.RealVariants {
				digests = append(digests, dlp.Digest(key, v))
			}
			if e.RealCanonical != "" {
				digests = append(digests, dlp.Digest(key, e.RealCanonical))
			}
		}
		if hits := dlp.Scan(payload, key, digests); len(hits) > 0 {
			return status.Error(codes.FailedPrecondition, "DLP_BLOCK")
		}
	}
	return nil
}

func (ss *sess) proto() *browserv1.Session {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	url, title := "", ""
	if ss.page != nil {
		url, title = ss.page.URL(), ss.page.Title()
	}
	return &browserv1.Session{
		Task: ss.task, State: ss.state, MaskedUrl: url, MaskedTitle: title,
		SnapshotVersion: ss.snapVer, LastAppliedSeq: ss.lastSeq,
		UpdatedAt: timestamppb.New(ss.updated), DegradedReasons: append([]string(nil), ss.degraded...),
	}
}

func (ss *sess) ack(seq uint64, applied, dup bool) *browserv1.ActionAck {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	url, title := "", ""
	if ss.page != nil {
		url, title = ss.page.URL(), ss.page.Title()
	}
	return &browserv1.ActionAck{
		Seq: seq, Applied: applied, Duplicate: dup, State: ss.state,
		SnapshotVersion: ss.snapVer, MaskedUrl: url, MaskedTitle: title,
	}
}

func (ss *sess) markApplied(seq uint64) {
	if seq == 0 {
		ss.nextSeq++
		seq = ss.nextSeq
	}
	ss.applied[seq] = struct{}{}
	if seq > ss.lastSeq {
		ss.lastSeq = seq
	}
	ss.updated = time.Now()
}

func (s *Service) StreamEvents(req *browserv1.StreamEventsRequest, srv browserv1.BrowserService_StreamEventsServer) error {
	_, err := s.get(req.Task)
	if err != nil {
		return err
	}
	return srv.Send(&browserv1.StreamEventsResponse{Event: &browserv1.SessionEvent{
		Task: req.Task, At: timestamppb.Now(),
		Event: &browserv1.SessionEvent_StateChanged{StateChanged: browserv1.SessionState_SESSION_STATE_WORKING},
	}})
}

func (s *Service) StreamMaskedDom(req *browserv1.StreamMaskedDomRequest, srv browserv1.BrowserService_StreamMaskedDomServer) error {
	ss, err := s.get(req.Task)
	if err != nil {
		return err
	}
	if err := srv.Send(&browserv1.StreamMaskedDomResponse{Frame: s.captureFrame(ss)}); err != nil {
		return err
	}
	ch, unsub := ss.subscribe()
	defer unsub()
	for {
		select {
		case <-srv.Context().Done():
			return srv.Context().Err()
		case fr := <-ch:
			if fr == nil {
				continue
			}
			if err := srv.Send(&browserv1.StreamMaskedDomResponse{Frame: fr}); err != nil {
				return err
			}
		}
	}
}

func (s *Service) workerSessionJSON(ss *sess) map[string]any {
	maps := s.mappings(ss.task)
	url, title := "", ""
	if ss.page != nil {
		url = swap.Replace(ss.page.URL(), maps, swap.Tokenize)
		title = swap.Replace(ss.page.Title(), maps, swap.Tokenize)
	}
	if len(title) > 300 {
		title = title[:300]
	}
	st := ss.status
	if st == "" {
		st = "active"
	}
	return map[string]any{
		"id": ss.workerID, "title": title, "url": url, "status": st,
		"updatedAt": ss.updated.UTC().Format(time.RFC3339Nano),
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Service) lookupByWorkerID(id string) (*sess, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ss := range s.sessions {
		if ss.workerID == id {
			return ss, nil
		}
	}
	return nil, fmt.Errorf("SESSION_CLOSED")
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func init() { _ = log.Default() }
