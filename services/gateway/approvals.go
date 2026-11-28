package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
)

func (s *Server) listApprovals(w http.ResponseWriter, _ *http.Request) {
	if s.Policy == nil {
		writeJSON(w, 200, map[string]any{"approvals": []any{}})
		return
	}
	var out []map[string]any
	for _, a := range s.Policy.Pending() {
		details := map[string]string{}
		if a.Details != nil {
			for k, v := range a.Details.Fields {
				details[k] = v.GetStringValue()
			}
		}
		id := ""
		if a.Task != nil {
			id = a.Task.TaskId
		}
		out = append(out, map[string]any{
			"approval_id": a.ApprovalId,
			"task_id":     id,
			"class":       strings.TrimPrefix(a.Class.String(), "ACTION_CLASS_"),
			"summary":     a.Summary,
			"details":     details,
		})
	}
	if out == nil {
		out = []map[string]any{}
	}
	writeJSON(w, 200, map[string]any{"approvals": out})
}

func (s *Server) resolveApproval(w http.ResponseWriter, r *http.Request) {
	if s.Policy == nil {
		http.Error(w, "no policy", 503)
		return
	}
	id := r.PathValue("id")
	var body struct {
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body)
	out := policyv1.ApprovalOutcome_APPROVAL_OUTCOME_APPROVED
	if strings.EqualFold(body.Outcome, "reject") || strings.EqualFold(body.Outcome, "rejected") {
		out = policyv1.ApprovalOutcome_APPROVAL_OUTCOME_REJECTED
	}
	ref, err := s.Policy.Resolve(id, out, "web:e-dev")
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "sequence": ref.GetSequence()})
}

func (s *Server) takeover(w http.ResponseWriter, r *http.Request) {
	if s.Browser == nil {
		http.Error(w, "no browser", 503)
		return
	}
	id := r.PathValue("id")
	var body struct {
		Start bool `json:"start"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&body)
	_, err := s.Browser.Takeover(r.Context(), &browserv1.TakeoverRequest{
		Task:  &commonv1.TaskRef{TaskId: id, SessionId: id, Tenant: &commonv1.TenantRef{TenantId: "dev"}},
		Start: body.Start,
	})
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "takeover": body.Start})
}

func (s *Server) enroll(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Channel    string `json:"channel"`
		Address    string `json:"address"`
		EmployeeID string `json:"employee_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&body); err != nil {
		http.Error(w, "bad json", 400)
		return
	}
	if body.EmployeeID == "" {
		body.EmployeeID = "e-dev"
	}
	sig := s.Registry.Enroll(body.Channel, body.Address, body.EmployeeID)
	writeJSON(w, 200, map[string]any{"ok": true, "signature": sig})
}
