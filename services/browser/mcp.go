package browser

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
)

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcRes struct {
	JSONRPC string  `json:"jsonrpc"`
	ID      any     `json:"id"`
	Result  any     `json:"result,omitempty"`
	Error   *rpcErr `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Service) serveMCP(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", 400)
		return
	}
	var req rpcReq
	if json.Unmarshal(b, &req) != nil {
		writeJSON(w, 200, rpcRes{JSONRPC: "2.0", Error: &rpcErr{Code: -32700, Message: "parse error"}})
		return
	}
	res := rpcRes{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		res.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "clara-browser", "version": "0.1.0"},
		}
	case "tools/list":
		res.Result = map[string]any{"tools": mcpTools()}
	case "tools/call":
		out, err := s.mcpCall(r, req.Params)
		if err != nil {
			res.Error = &rpcErr{Code: -32000, Message: err.Error()}
		} else {
			res.Result = out
		}
	default:
		res.Error = &rpcErr{Code: -32601, Message: "method not found"}
	}
	writeJSON(w, 200, res)
}

func mcpTools() []map[string]any {
	names := []string{"navigate", "snapshot", "screenshot", "click", "type", "fill", "press", "scroll", "select", "upload", "download", "request_secure_input", "done"}
	var out []map[string]any
	for _, n := range names {
		out = append(out, map[string]any{
			"name": n, "description": n,
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{
				"session_id": map[string]string{"type": "string"},
			}},
		})
	}
	return out
}

func (s *Service) mcpCall(r *http.Request, params json.RawMessage) (any, error) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, we("INVALID_BODY", "bad tools/call", 400)
	}
	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}
	sid, _ := p.Arguments["session_id"].(string)
	ss, err := s.lookupByWorkerID(strings.ToLower(sid))
	if err != nil {
		return nil, we("SESSION_CLOSED", err.Error(), 409)
	}
	task := ss.task
	ctx := r.Context()
	text := func() string {
		t, _ := p.Arguments["text"].(string)
		return t
	}
	ref := func() string {
		v, _ := p.Arguments["ref"].(string)
		if v == "" {
			v, _ = p.Arguments["selector"].(string)
		}
		return v
	}
	target := func() *browserv1.Target {
		if r := ref(); r != "" {
			if strings.HasPrefix(r, "#") || strings.ContainsAny(r, ".[") {
				return &browserv1.Target{Target: &browserv1.Target_Selector{Selector: r}}
			}
			return &browserv1.Target{Target: &browserv1.Target_Ref{Ref: r}}
		}
		return nil
	}
	ss.mu.Lock()
	ss.nextSeq++
	seq := ss.nextSeq
	ss.mu.Unlock()
	switch p.Name {
	case "navigate":
		u, _ := p.Arguments["url"].(string)
		ack, err := s.navigate(ctx, task, seq, u)
		if err != nil {
			return nil, err
		}
		return content(ack.MaskedUrl), nil
	case "snapshot":
		resp, err := s.Snapshot(ctx, &browserv1.SnapshotRequest{Task: task})
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(resp)
		return content(string(b)), nil
	case "screenshot":
		resp, err := s.Screenshot(ctx, &browserv1.ScreenshotRequest{Task: task})
		if err != nil {
			return nil, err
		}
		return map[string]any{"content": []map[string]any{{"type": "image", "mimeType": "image/png", "data": len(resp.Png)}}}, nil
	case "click":
		ack, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Click{Click: &browserv1.ClickAction{Target: target()}}})
		if err != nil {
			return nil, err
		}
		if ack.ErrorCode != "" && ack.State != browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL {
			return nil, fmt.Errorf("%s: %s", ack.ErrorCode, ack.ErrorMessage)
		}
		return content(ack.State.String()), nil
	case "fill":
		ack, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Fill{Fill: &browserv1.FillAction{Target: target(), Text: text()}}})
		if err != nil {
			return nil, err
		}
		if ack.ErrorCode != "" {
			return nil, fmt.Errorf("%s: %s", ack.ErrorCode, ack.ErrorMessage)
		}
		return content(ack.State.String()), nil
	case "type":
		ack, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Type{Type: &browserv1.TypeAction{Text: text()}}})
		if err != nil {
			return nil, err
		}
		return content(ack.State.String()), nil
	case "press":
		k, _ := p.Arguments["key"].(string)
		_, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Press{Press: &browserv1.PressAction{Key: k}}})
		return content("ok"), err
	case "scroll":
		dy, _ := num(p.Arguments["delta_y"])
		_, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Scroll{Scroll: &browserv1.ScrollAction{DeltaY: int32(dy)}}})
		return content("ok"), err
	case "select":
		vals, _ := p.Arguments["values"].([]any)
		var vs []string
		for _, v := range vals {
			vs = append(vs, strings.TrimSpace(toStr(v)))
		}
		_, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Select{Select: &browserv1.SelectAction{Target: target(), Values: vs}}})
		return content("ok"), err
	case "upload":
		fr, _ := p.Arguments["file_ref"].(string)
		ack, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Upload{Upload: &browserv1.UploadAction{Target: target(), FileRef: fr}}})
		if err != nil {
			return nil, err
		}
		if ack.ErrorCode != "" {
			return nil, fmt.Errorf("%s: %s", ack.ErrorCode, ack.ErrorMessage)
		}
		return content("ok"), nil
	case "download":
		_, err := s.act(ctx, task, seq, &browserv1.Action{Action: &browserv1.Action_Download{Download: &browserv1.DownloadAction{}}})
		return content("ok"), err
	case "request_secure_input":
		kind := browserv1.SecureInputKind_SECURE_INPUT_KIND_PASSWORD
		if k, _ := p.Arguments["kind"].(string); strings.Contains(strings.ToLower(k), "otp") {
			kind = browserv1.SecureInputKind_SECURE_INPUT_KIND_ONE_TIME_CODE
		}
		if k, _ := p.Arguments["kind"].(string); strings.Contains(strings.ToLower(k), "cvv") {
			kind = browserv1.SecureInputKind_SECURE_INPUT_KIND_CARD_CVV
		}
		resp, err := s.RequestSecureInput(ctx, &browserv1.RequestSecureInputRequest{Task: task, Seq: seq, Kind: kind, Target: target()})
		if err != nil {
			return nil, err
		}
		return content(resp.Status), nil
	case "done":
		_, err := s.Done(ctx, &browserv1.DoneRequest{Task: task, Seq: seq, Message: text()})
		return content("ok"), err
	default:
		return nil, we("INVALID_BODY", "unknown tool", 400)
	}
}

func content(text string) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
}

func toStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

var _ = commonv1.Region_REGION_US
