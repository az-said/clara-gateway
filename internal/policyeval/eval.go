// Package policyeval is the policy engine (ADR 0020, Phase 5 gRPC wrap).
package policyeval

import (
	"fmt"
	"strings"
	"sync"
	"time"

	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type pending struct {
	req      *policyv1.ApprovalRequest
	wait     chan policyv1.ApprovalOutcome
	resolved bool
}

// Engine evaluates actions and holds ASK decisions until Resolve.
type Engine struct {
	mu          sync.Mutex
	pending     map[string]*pending
	allow       map[string][]string
	watchers    []chan *policyv1.ApprovalRequest
	auditLog    *audit.Log
	AutoResolve bool
}

func New() *Engine {
	return &Engine{
		pending:  map[string]*pending{},
		allow:    map[string][]string{},
		auditLog: audit.New(),
	}
}

func (e *Engine) SetLog(l *audit.Log) {
	if l != nil {
		e.auditLog = l
	}
}

func (e *Engine) Evaluate(req *policyv1.EvaluateRequest) *policyv1.EvaluateResponse {
	class := req.GetClass()
	dec := policyv1.Decision_DECISION_ALLOW
	reason := "allow"
	switch class {
	case policyv1.ActionClass_ACTION_CLASS_PAYMENT,
		policyv1.ActionClass_ACTION_CLASS_DESTRUCTIVE_SETTING:
		dec = policyv1.Decision_DECISION_ASK
		reason = "irreversible"
	case policyv1.ActionClass_ACTION_CLASS_EGRESS_EXPANSION:
		dec = policyv1.Decision_DECISION_DENY
		reason = "allowlist expansion denied"
	case policyv1.ActionClass_ACTION_CLASS_AUTH,
		policyv1.ActionClass_ACTION_CLASS_SECURE_INPUT:
		dec = policyv1.Decision_DECISION_ALLOW
		reason = "vault-held secret; recorded"
	}
	if req.GetPage() != nil && (req.GetPage().HasCardFields && class == policyv1.ActionClass_ACTION_CLASS_SUBMIT ||
		req.GetPage().LooksLikeCheckout && (class == policyv1.ActionClass_ACTION_CLASS_CLICK || class == policyv1.ActionClass_ACTION_CLASS_SUBMIT)) {
		if looksPay(req.GetPage().GetTargetLabel()) || req.GetPage().HasCardFields && class == policyv1.ActionClass_ACTION_CLASS_SUBMIT {
			dec = policyv1.Decision_DECISION_ASK
			reason = "checkout submit"
			class = policyv1.ActionClass_ACTION_CLASS_PAYMENT
		}
	}

	// I3: PAYMENT / AUTH / SECURE_INPUT always write the chain before return.
	auditRef := e.append("policy.decision", req.GetTask(), map[string]string{
		"decision": dec.String(),
		"class":    class.String(),
		"reason":   reason,
		"seq":      fmt.Sprintf("%d", req.GetActionSeq()),
	})
	resp := &policyv1.EvaluateResponse{Decision: dec, Reason: reason, Audit: auditRef}
	if dec == policyv1.Decision_DECISION_ASK {
		id := fmt.Sprintf("appr-%d", time.Now().UnixNano())
		summary := approvalSummary(reason, req)
		p := &pending{
			req: &policyv1.ApprovalRequest{
				ApprovalId: id,
				Task:       req.Task,
				Employee:   req.Employee,
				Class:      class,
				Summary:    summary,
				Details:    req.Details,
				CreatedAt:  timestamppb.Now(),
				ExpiresAt:  timestamppb.New(time.Now().Add(10 * time.Minute)),
			},
			wait: make(chan policyv1.ApprovalOutcome, 1),
		}
		e.mu.Lock()
		e.pending[id] = p
		watchers := append([]chan *policyv1.ApprovalRequest(nil), e.watchers...)
		e.mu.Unlock()
		resp.ApprovalId = id
		for _, ch := range watchers {
			select {
			case ch <- proto.Clone(p.req).(*policyv1.ApprovalRequest):
			default:
			}
		}
		if e.AutoResolve {
			go func() {
				time.Sleep(20 * time.Millisecond)
				_, _ = e.Resolve(id, policyv1.ApprovalOutcome_APPROVAL_OUTCOME_APPROVED, "auto")
			}()
		}
	}
	return resp
}

func approvalSummary(reason string, req *policyv1.EvaluateRequest) string {
	label := ""
	if req.GetPage() != nil {
		label = req.GetPage().GetTargetLabel()
	}
	parts := []string{reason}
	if label != "" {
		parts = append(parts, label)
	}
	if req.Details != nil {
		for _, k := range []string{"merchant", "last4", "traveler", "amount"} {
			if v := req.Details.Fields[k]; v != nil && v.GetStringValue() != "" {
				parts = append(parts, k+"="+v.GetStringValue())
			}
		}
	}
	return strings.Join(parts, " · ")
}

func looksPay(label string) bool {
	l := strings.ToLower(label)
	for _, k := range []string{"pay", "purchase", "confirm", "buy now", "place order", "submit payment"} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

func (e *Engine) Resolve(id string, outcome policyv1.ApprovalOutcome, by string) (*commonv1.AuditRef, error) {
	e.mu.Lock()
	p := e.pending[id]
	if p == nil {
		e.mu.Unlock()
		return nil, fmt.Errorf("unknown approval %s", id)
	}
	if p.resolved {
		e.mu.Unlock()
		return nil, fmt.Errorf("approval already resolved")
	}
	p.resolved = true
	e.mu.Unlock()
	select {
	case p.wait <- outcome:
	default:
	}
	return e.append("policy.approval", p.req.Task, map[string]string{
		"approval_id": id,
		"outcome":     outcome.String(),
		"by":          by,
	}), nil
}

func (e *Engine) Wait(id string, timeout time.Duration) (policyv1.ApprovalOutcome, error) {
	e.mu.Lock()
	p := e.pending[id]
	e.mu.Unlock()
	if p == nil {
		return policyv1.ApprovalOutcome_APPROVAL_OUTCOME_UNSPECIFIED, fmt.Errorf("unknown approval")
	}
	select {
	case o := <-p.wait:
		return o, nil
	case <-time.After(timeout):
		return policyv1.ApprovalOutcome_APPROVAL_OUTCOME_EXPIRED, nil
	}
}

func (e *Engine) Pending() []*policyv1.ApprovalRequest {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []*policyv1.ApprovalRequest
	for _, p := range e.pending {
		if !p.resolved {
			out = append(out, proto.Clone(p.req).(*policyv1.ApprovalRequest))
		}
	}
	return out
}

func (e *Engine) Subscribe() chan *policyv1.ApprovalRequest {
	ch := make(chan *policyv1.ApprovalRequest, 8)
	e.mu.Lock()
	e.watchers = append(e.watchers, ch)
	e.mu.Unlock()
	return ch
}

func (e *Engine) SetAllowlist(taskID string, hosts []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.allow[taskID] = append([]string(nil), hosts...)
}

func (e *Engine) Allowlist(taskID string) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.allow[taskID]...)
}

func (e *Engine) ProposeExpansion(task *commonv1.TaskRef, host, reason string) *policyv1.ProposeEgressExpansionResponse {
	ev := e.Evaluate(&policyv1.EvaluateRequest{
		Task: task, Class: policyv1.ActionClass_ACTION_CLASS_EGRESS_EXPANSION,
		DestinationUrl: host, Page: &policyv1.PageContext{Url: host, TargetLabel: reason},
	})
	return &policyv1.ProposeEgressExpansionResponse{
		Decision: ev.Decision, Reason: ev.Reason, ApprovalId: ev.ApprovalId, Audit: ev.Audit,
	}
}

func (e *Engine) append(kind string, task *commonv1.TaskRef, payload map[string]string) *commonv1.AuditRef {
	if e.auditLog == nil {
		e.auditLog = audit.New()
	}
	return e.auditLog.Append(kind, "clara-policy", task, payload)
}

func (e *Engine) Decisions() int {
	n := 0
	for _, a := range e.auditLog.Items("") {
		if a.Kind == "policy.decision" {
			n++
		}
	}
	return n
}

func (e *Engine) Log() *audit.Log { return e.auditLog }

func (e *Engine) HasDecision(class policyv1.ActionClass) bool {
	want := class.String()
	for _, a := range e.auditLog.Items("") {
		if a.Kind != "policy.decision" || a.Payload == nil {
			continue
		}
		if a.Payload.Fields["class"].GetStringValue() == want {
			return true
		}
	}
	return false
}
