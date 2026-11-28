package browser

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/region"
)

var sessionUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type workerError struct {
	code   string
	msg    string
	status int
}

func (e workerError) Error() string { return e.msg }

func we(code, msg string, status int) workerError { return workerError{code, msg, status} }

// WorkerHTTP is the OpenMuse Playwright-worker shim (ADR 0021).
func (s *Service) WorkerHTTP(token string) http.Handler {
	tokenHash := sha256.Sum256([]byte("Bearer " + token))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /mcp", s.handleMCP)
	s.mountProjection(mux, token)
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" || strings.HasPrefix(r.URL.Path, "/s/") {
				next.ServeHTTP(w, r)
				return
			}
			sum := sha256.Sum256([]byte(r.Header.Get("Authorization")))
			if subtle.ConstantTimeCompare(sum[:], tokenHash[:]) != 1 {
				writeErr(w, we("UNAUTHORIZED", "Worker authentication is required.", 401))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	inner := http.NewServeMux()
	inner.HandleFunc("GET /sessions", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		var list []map[string]any
		for _, ss := range s.sessions {
			list = append(list, s.workerSessionJSON(ss))
		}
		s.mu.Unlock()
		if list == nil {
			list = []map[string]any{}
		}
		writeJSON(w, 200, list)
	})
	inner.HandleFunc("POST /sessions", func(w http.ResponseWriter, r *http.Request) {
		body, err := readJSON(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		id, _ := body["id"].(string)
		rawURL, _ := body["url"].(string)
		if !sessionUUID.MatchString(strings.ToLower(id)) {
			writeErr(w, we("INVALID_SESSION", "A valid UUID session ID is required.", 400))
			return
		}
		id = strings.ToLower(id)
		task := s.taskFor(id)
		hosts := []string{}
		if h := hostFrom(rawURL); h != "" {
			hosts = append(hosts, h)
		}
		_, err = s.ProvisionSession(r.Context(), &browserv1.ProvisionSessionRequest{
			Task: task, Employee: s.empFor(), Region: region.Deploy(),
			EgressAllowedHosts: hosts, IdleTimeoutS: defaultIdleS,
		})
		if err != nil {
			writeErr(w, mapGRPC(err))
			return
		}
		ss, _ := s.get(task)
		ss.otpSource = originOf(rawURL)
		_, _ = s.AttachAgent(r.Context(), &browserv1.AttachAgentRequest{Task: task})
		if rawURL != "" {
			ack, nerr := s.navigate(r.Context(), task, 1, rawURL)
			if nerr != nil {
				writeErr(w, mapGRPC(nerr))
				return
			}
			if ack.ErrorCode != "" {
				writeErr(w, we(ack.ErrorCode, ack.ErrorMessage, 400))
				return
			}
		}
		writeJSON(w, 201, s.workerSessionJSON(ss))
	})
	inner.HandleFunc("POST /sessions/{id}/navigate", func(w http.ResponseWriter, r *http.Request) {
		ss, task, err := s.sessionFromPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		body, err := readJSON(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		rawURL, _ := body["url"].(string)
		ss.mu.Lock()
		ss.nextSeq++
		seq := ss.nextSeq
		ss.mu.Unlock()
		ack, nerr := s.navigate(r.Context(), task, seq, rawURL)
		if nerr != nil {
			writeErr(w, mapGRPC(nerr))
			return
		}
		if ack.ErrorCode != "" {
			st := 400
			if ack.ErrorCode == "BLOCKED_URL" {
				st = 400
			}
			writeErr(w, we(ack.ErrorCode, ack.ErrorMessage, st))
			return
		}
		writeJSON(w, 200, s.workerSessionJSON(ss))
	})
	inner.HandleFunc("POST /sessions/{id}/close", func(w http.ResponseWriter, r *http.Request) {
		ss, task, err := s.sessionFromPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		_, _ = s.Teardown(r.Context(), &browserv1.TeardownRequest{Task: task, Reason: "close"})
		ss.status = "closed"
		writeJSON(w, 200, s.workerSessionJSON(ss))
	})
	inner.HandleFunc("GET /sessions/{id}/screenshot", func(w http.ResponseWriter, r *http.Request) {
		_, task, err := s.sessionFromPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		resp, err := s.Screenshot(r.Context(), &browserv1.ScreenshotRequest{Task: task, Width: screenshotW, Height: screenshotH})
		if err != nil {
			writeErr(w, mapGRPC(err))
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(200)
		_, _ = w.Write(resp.Png)
	})
	inner.HandleFunc("GET /sessions/{id}/read", func(w http.ResponseWriter, r *http.Request) {
		_, task, err := s.sessionFromPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		resp, err := s.Read(r.Context(), &browserv1.ReadRequest{Task: task, MaxChars: readCap})
		if err != nil {
			writeErr(w, mapGRPC(err))
			return
		}
		writeJSON(w, 200, map[string]any{
			"url": resp.MaskedUrl, "title": resp.MaskedTitle, "text": resp.MaskedText, "truncated": resp.Truncated,
		})
	})
	inner.HandleFunc("POST /sessions/{id}/input", func(w http.ResponseWriter, r *http.Request) {
		ss, task, err := s.sessionFromPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		body, err := readJSON(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		ss.mu.Lock()
		ss.nextSeq++
		seq := ss.nextSeq
		ss.mu.Unlock()
		act, err := inputToAction(body)
		if err != nil {
			writeErr(w, err)
			return
		}
		ack, aerr := s.act(r.Context(), task, seq, act)
		if aerr != nil {
			writeErr(w, mapGRPC(aerr))
			return
		}
		if ack.ErrorCode != "" && !ack.Applied && ack.State != browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL {
			writeErr(w, we(ack.ErrorCode, ack.ErrorMessage, 400))
			return
		}
		if ack.State == browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL {
			_, _ = s.Policy.Wait(ack.ApprovalId, 15*time.Second)
		}
		writeJSON(w, 200, s.workerSessionJSON(ss))
	})
	inner.HandleFunc("GET /sessions/{id}/downloads", func(w http.ResponseWriter, r *http.Request) {
		_, task, err := s.sessionFromPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		resp, err := s.ListDownloads(r.Context(), &browserv1.ListDownloadsRequest{Task: task})
		if err != nil {
			writeErr(w, mapGRPC(err))
			return
		}
		var dls []map[string]any
		for _, d := range resp.Downloads {
			dls = append(dls, map[string]any{"id": d.DownloadId, "name": d.MaskedFilename, "size": d.SizeBytes, "mimeType": "application/pdf"})
		}
		if dls == nil {
			dls = []map[string]any{}
		}
		writeJSON(w, 200, map[string]any{"downloads": dls, "failures": []any{}})
	})
	inner.HandleFunc("GET /sessions/{id}/downloads/{did}", func(w http.ResponseWriter, r *http.Request) {
		_, task, err := s.sessionFromPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		resp, err := s.GetDownload(r.Context(), &browserv1.GetDownloadRequest{Task: task, DownloadId: r.PathValue("did")})
		if err != nil {
			writeErr(w, mapGRPC(err))
			return
		}
		if uint64(len(resp.MaskedContent)) > maxPDF {
			writeErr(w, we("DOWNLOAD_TOO_LARGE", "PDF exceeds 10 MiB.", 413))
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="`+resp.Meta.MaskedFilename+`"`)
		w.WriteHeader(200)
		_, _ = w.Write(resp.MaskedContent)
	})
	return auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/health" || r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/s/") {
			mux.ServeHTTP(w, r)
			return
		}
		inner.ServeHTTP(w, r)
	}))
}

func (s *Service) sessionFromPath(r *http.Request) (*sess, *commonv1.TaskRef, error) {
	id := strings.ToLower(r.PathValue("id"))
	if !sessionUUID.MatchString(id) {
		return nil, nil, we("INVALID_SESSION", "A valid UUID session ID is required.", 400)
	}
	ss, err := s.lookupByWorkerID(id)
	if err != nil {
		return nil, nil, we("SESSION_CLOSED", "Open this browser session before using its console.", 409)
	}
	return ss, ss.task, nil
}

func (s *Service) taskFor(id string) *commonv1.TaskRef {
	ten := &commonv1.TenantRef{TenantId: envOr("CLARA_TENANT_ID", "dev"), Region: region.Deploy()}
	return &commonv1.TaskRef{Tenant: ten, TaskId: id, SessionId: id}
}

func (s *Service) empFor() *commonv1.EmployeeRef {
	ten := &commonv1.TenantRef{TenantId: envOr("CLARA_TENANT_ID", "dev"), Region: region.Deploy()}
	return &commonv1.EmployeeRef{Tenant: ten, EmployeeId: envOr("CLARA_EMPLOYEE_ID", "e-dev")}
}

func inputToAction(body map[string]any) (*browserv1.Action, error) {
	typ, _ := body["type"].(string)
	switch typ {
	case "click":
		x, _ := num(body["x"])
		y, _ := num(body["y"])
		return &browserv1.Action{Action: &browserv1.Action_Click{Click: &browserv1.ClickAction{
			Target: &browserv1.Target{Target: &browserv1.Target_Xy{Xy: &browserv1.Point{X: int32(x), Y: int32(y)}}},
		}}}, nil
	case "text":
		t, _ := body["text"].(string)
		if len(t) > 10000 {
			return nil, we("INVALID_BODY", "Text input is limited to 10,000 characters.", 400)
		}
		return &browserv1.Action{Action: &browserv1.Action_Fill{Fill: &browserv1.FillAction{Text: t}}}, nil
	case "key":
		k, _ := body["key"].(string)
		return &browserv1.Action{Action: &browserv1.Action_Press{Press: &browserv1.PressAction{Key: k}}}, nil
	case "scroll":
		dy, _ := num(body["deltaY"])
		return &browserv1.Action{Action: &browserv1.Action_Scroll{Scroll: &browserv1.ScrollAction{DeltaY: int32(dy)}}}, nil
	default:
		return nil, we("INVALID_BODY", "Unknown input type.", 400)
	}
}

func num(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

func readJSON(r *http.Request) (map[string]any, error) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return nil, we("INVALID_BODY", "A JSON request body is required.", 400)
	}
	var buf strings.Builder
	n, err := io.Copy(&buf, io.LimitReader(r.Body, 64*1024+1))
	if err != nil {
		return nil, we("INVALID_BODY", "invalid body", 400)
	}
	if n > 64*1024 {
		return nil, we("BODY_TOO_LARGE", "Request body exceeds 64 KiB.", 413)
	}
	var m map[string]any
	if json.Unmarshal([]byte(buf.String()), &m) != nil {
		return nil, we("INVALID_BODY", "A JSON object is required.", 400)
	}
	return m, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	if we, ok := err.(workerError); ok {
		writeJSON(w, we.status, map[string]any{"error": map[string]string{"code": we.code, "message": we.msg}})
		return
	}
	writeJSON(w, 500, map[string]any{"error": map[string]string{"code": "WORKER_FAILURE", "message": err.Error()}})
}

func mapGRPC(err error) error {
	if err == nil {
		return nil
	}
	s := err.Error()
	switch {
	case strings.Contains(s, "SESSION_LIMIT"):
		return we("SESSION_LIMIT", s, 409)
	case strings.Contains(s, "SESSION_CLOSED"):
		return we("SESSION_CLOSED", s, 409)
	case strings.Contains(s, "BLOCKED_URL"):
		return we("BLOCKED_URL", s, 400)
	case strings.Contains(s, "BROWSER_UNAVAILABLE"):
		return we("BROWSER_UNAVAILABLE", s, 503)
	case strings.Contains(s, "NAVIGATION_FAILED"):
		return we("NAVIGATION_FAILED", s, 502)
	case strings.Contains(s, "DOWNLOAD_TOO_LARGE"):
		return we("DOWNLOAD_TOO_LARGE", s, 413)
	}
	return we("WORKER_FAILURE", s, 500)
}

func hostFrom(raw string) string {
	s := raw
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "https://")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	return s
}

func originOf(raw string) string {
	if i := strings.Index(raw, "://"); i >= 0 {
		rest := raw[i+3:]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			return raw[:i+3+j]
		}
		return raw
	}
	return ""
}

func (s *Service) handleMCP(w http.ResponseWriter, r *http.Request) {
	s.serveMCP(w, r)
}

var _ context.Context
