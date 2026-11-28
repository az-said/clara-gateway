// Package gateway is clara-gateway web chat + the Clara dual-pane console (Phase 4).
package gateway

import (
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/gen/go/clara/router/v1/routerv1connect"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"github.com/az-said/clara-gateway/internal/ratelimit"
	"github.com/az-said/clara-gateway/internal/region"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/browser"
	"github.com/az-said/clara-gateway/services/gateway/channels/imessage"
	"github.com/az-said/clara-gateway/services/gateway/channels/whatsapp"
	"github.com/az-said/clara-gateway/services/router"
)

// Server is the web-chat channel (ADR 0025 demo-auth) plus Phase 5 channels.
type Server struct {
	Router   *router.Service
	Vault    *vaultmem.Vault
	Log      *audit.Log
	Policy   *policyeval.Engine
	Browser  *browser.Service
	Registry *imessage.Registry
	IM       imessage.Bridge
	WA       *whatsapp.Cloud
	Token    string // demo session token
	Limit    *ratelimit.Window
}

func New(rt *router.Service, v *vaultmem.Vault, log *audit.Log) *Server {
	if log == nil {
		log = audit.New()
	}
	n := 120
	if raw := strings.TrimSpace(os.Getenv("CLARA_CHAT_RATE")); raw != "" {
		fmt.Sscanf(raw, "%d", &n)
	}
	return &Server{
		Router: rt, Vault: v, Log: log, Token: "clara-demo",
		Registry: imessage.NewRegistry(""),
		Limit:    ratelimit.New(n, time.Minute),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /", s.demoPage)
	mux.HandleFunc("POST /v1/session", s.session)
	mux.HandleFunc("POST /v1/chat", s.chat)
	mux.HandleFunc("GET /v1/tasks/{id}", s.getTask)
	mux.HandleFunc("GET /v1/tasks/{id}/panes", s.panes)
	mux.HandleFunc("GET /v1/tasks/{id}/audit", s.auditLog)
	mux.HandleFunc("GET /v1/audit/export", s.auditExport)
	mux.HandleFunc("GET /v1/inbox", s.inbox)
	mux.HandleFunc("GET /v1/events", s.events)
	mux.HandleFunc("GET /v1/approvals", s.listApprovals)
	mux.HandleFunc("POST /v1/approvals/{id}/resolve", s.resolveApproval)
	mux.HandleFunc("POST /v1/tasks/{id}/takeover", s.takeover)
	mux.HandleFunc("POST /v1/tasks/{id}/cancel", s.cancelTask)
	mux.HandleFunc("POST /v1/enroll", s.enroll)
	mux.HandleFunc("GET /v1/whatsapp/webhook", s.whatsappVerify)
	mux.HandleFunc("POST /v1/whatsapp/webhook", s.whatsappInbound)
	mux.HandleFunc("POST /v1/imessage/webhook", s.imessageInbound)
	var connectH http.Handler
	if s.Router != nil {
		_, connectH = routerv1connect.NewRouterServiceHandler(&connectRouter{inner: s.Router, limit: s.Limit})
	}
	return cors(s.auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if connectH != nil && strings.HasPrefix(r.URL.Path, "/clara.router.v1.RouterService/") {
			connectH.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})))
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/health" || r.URL.Path == "/v1/session" ||
			strings.HasPrefix(r.URL.Path, "/v1/whatsapp/webhook") || r.URL.Path == "/v1/imessage/webhook" {
			next.ServeHTTP(w, r)
			return
		}
		c, _ := r.Cookie("clara_demo")
		if r.Header.Get("X-Clara-Demo") == s.Token || (c != nil && c.Value == s.Token) {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Clara-Demo, Connect-Protocol-Version, Connect-Timeout-Ms")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "clara_demo", Value: s.Token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	writeJSON(w, 200, map[string]string{"token": s.Token, "employee_id": "e-dev"})
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text       string `json:"text"`
		EmployeeID string `json:"employee_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, "bad json", 400)
		return
	}
	empID := body.EmployeeID
	if empID == "" {
		empID = "e-dev"
	}
	if s.Limit != nil && !s.Limit.Allow("intake:"+empID) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "rate limited", http.StatusTooManyRequests)
		return
	}
	resp, err := s.Router.CreateTask(r.Context(), &routerv1.CreateTaskRequest{
		Employee: &commonv1.EmployeeRef{
			Tenant:     &commonv1.TenantRef{TenantId: "dev", Region: region.Deploy()},
			EmployeeId: empID,
		},
		Channel:         routerv1.Channel_CHANNEL_WEB,
		ChannelIdentity: "demo:" + empID,
		Text:            body.Text,
		IdempotencyKey:  time.Now().Format(time.RFC3339Nano),
	})
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, 200, taskJSON(resp.Task))
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := s.Router.GetTask(r.Context(), &routerv1.GetTaskRequest{
		Ref: &commonv1.TaskRef{TaskId: id, SessionId: id, Tenant: &commonv1.TenantRef{TenantId: "dev"}},
	})
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	writeJSON(w, 200, taskJSON(resp.Task))
}

func (s *Server) cancelTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&body)
	resp, err := s.Router.CancelTask(r.Context(), &routerv1.CancelTaskRequest{
		Ref:    &commonv1.TaskRef{TaskId: id, SessionId: id, Tenant: &commonv1.TenantRef{TenantId: "dev"}},
		Reason: body.Reason,
	})
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	writeJSON(w, 200, taskJSON(resp.Task))
}

func (s *Server) panes(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	agent, merchant := s.Router.Panes(id)
	writeJSON(w, 200, map[string]any{
		"task_id":       id,
		"agent_view":    agent,
		"merchant_view": merchant,
		"masked_prompt": s.Router.MaskedPrompt(id),
		"persona_name":  seed.PersonaName,
		"persona_email": seed.PersonaEmail,
	})
}

func (s *Server) auditLog(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	items := s.Log.Items(id)
	chainErr := s.Log.Verify()
	var out []map[string]any
	for _, e := range items {
		payload := map[string]string{}
		if e.Payload != nil {
			for k, v := range e.Payload.Fields {
				payload[k] = v.GetStringValue()
			}
		}
		out = append(out, map[string]any{
			"sequence":   e.Sequence,
			"at":         e.At.AsTime().Format(time.RFC3339Nano),
			"kind":       e.Kind,
			"actor":      e.Actor,
			"task_id":    e.TaskId,
			"payload":    payload,
			"prev_hash":  hex.EncodeToString(e.PrevHash),
			"entry_hash": hex.EncodeToString(e.EntryHash),
		})
	}
	if out == nil {
		out = []map[string]any{}
	}
	writeJSON(w, 200, map[string]any{"entries": out, "chain_ok": chainErr == nil})
}

func (s *Server) auditExport(w http.ResponseWriter, r *http.Request) {
	b, err := s.Log.Export(r.URL.Query().Get("task"))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/jsonl")
	w.Header().Set("Content-Disposition", `attachment; filename="clara-audit.jsonl"`)
	w.WriteHeader(200)
	_, _ = w.Write(b)
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request) {
	msgs := s.Vault.ListDecoy(&commonv1.EmployeeRef{
		Tenant: &commonv1.TenantRef{TenantId: "dev"}, EmployeeId: "e-dev",
	}, nil)
	var out []map[string]any
	for _, m := range msgs {
		out = append(out, map[string]any{
			"message_id": m.MessageId,
			"channel":    m.Channel,
			"from":       m.From,
			"subject":    m.Subject,
			"body":       m.Body,
			"at":         m.ReceivedAt.AsTime().Format(time.RFC3339Nano),
		})
	}
	if out == nil {
		out = []map[string]any{}
	}
	writeJSON(w, 200, map[string]any{"messages": out})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("task")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no flush", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		resp, err := s.Router.GetTask(r.Context(), &routerv1.GetTaskRequest{
			Ref: &commonv1.TaskRef{TaskId: id, SessionId: id, Tenant: &commonv1.TenantRef{TenantId: "dev"}},
		})
		if err == nil {
			b, _ := json.Marshal(taskJSON(resp.Task))
			_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
			flusher.Flush()
			st := resp.Task.State
			if st == routerv1.TaskState_TASK_STATE_COMPLETED || st == routerv1.TaskState_TASK_STATE_FAILED || st == routerv1.TaskState_TASK_STATE_CANCELLED {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(400 * time.Millisecond):
		}
	}
}

func (s *Server) demoPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, demoHTML)
}

func taskJSON(t *routerv1.Task) map[string]any {
	if t == nil {
		return map[string]any{}
	}
	id := ""
	if t.Ref != nil {
		id = t.Ref.TaskId
	}
	return map[string]any{
		"task_id":        id,
		"state":          strings.TrimPrefix(t.State.String(), "TASK_STATE_"),
		"masked_summary": t.MaskedSummary,
		"failure_reason": t.FailureReason,
		"projection_url": t.ProjectionUrl,
		"mcp_url":        t.McpUrl,
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// demoHTML is the Clara split-screen console: without-Clara leak vs with-Clara decoy inbox.
//
//go:embed demo.html
var demoHTML string
