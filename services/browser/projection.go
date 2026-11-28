package browser

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	"github.com/az-said/clara-gateway/internal/domains"
	"github.com/az-said/clara-gateway/internal/egresscap"
	"github.com/az-said/clara-gateway/internal/swap"
)

//go:embed projection.html
var projectionFS embed.FS

func projectionHTML() string {
	b, err := projectionFS.ReadFile("projection.html")
	if err != nil {
		return "<!doctype html><title>projection</title>"
	}
	return string(b)
}

// CapToken is the capability query token for GET /s/<sid>?t= (HMAC of the
// worker secret and session id). Instinct's browser cannot set Authorization.
func CapToken(secret, sid string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("projection|" + strings.ToLower(sid)))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// ProjectionURL is the agent-facing viewer. Empty base uses CLARA_SECURE_ORIGIN
// (ADR 0037); Clara passes the worker listen address.
func ProjectionURL(base, sid, secret string) string {
	base = strings.TrimRight(base, "/")
	if base == "" {
		base = domains.SecureOrigin()
	}
	id := strings.ToLower(sid)
	return base + "/s/" + id + "?t=" + CapToken(secret, id)
}

func (s *Service) mountProjection(mux *http.ServeMux, token string) {
	mux.HandleFunc("GET /s/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := strings.ToLower(r.PathValue("id"))
		if !sessionUUID.MatchString(id) {
			writeErr(w, we("INVALID_SESSION", "A valid UUID session ID is required.", 400))
			return
		}
		if !checkCap(token, id, r.URL.Query().Get("t")) {
			writeErr(w, we("UNAUTHORIZED", "Projection token is required.", 401))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write([]byte(projectionHTML()))
	})
	mux.HandleFunc("GET /s/{id}/stream", func(w http.ResponseWriter, r *http.Request) {
		ss, _, err := s.projectionSession(r, token)
		if err != nil {
			writeErr(w, err)
			return
		}
		fl, ok := w.(http.Flusher)
		if !ok {
			writeErr(w, we("WORKER_FAILURE", "streaming unsupported", 500))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(200)
		writeSSE(w, fl, s.captureFrame(ss))
		ch, unsub := ss.subscribe()
		defer unsub()
		tick := time.NewTicker(400 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case fr := <-ch:
				if fr != nil {
					writeSSE(w, fl, fr)
				}
			case <-tick.C:
				writeSSE(w, fl, s.captureFrame(ss))
			}
		}
	})
	mux.HandleFunc("POST /s/{id}/input", func(w http.ResponseWriter, r *http.Request) {
		ss, task, err := s.projectionSession(r, token)
		if err != nil {
			writeErr(w, err)
			return
		}
		body, err := readJSON(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		seq, _ := num(body["seq"])
		if seq == 0 {
			ss.mu.Lock()
			ss.nextSeq++
			seq = float64(ss.nextSeq)
			ss.mu.Unlock()
		}
		act, err := inputToAction(body)
		if err != nil {
			writeErr(w, err)
			return
		}
		ack, aerr := s.act(r.Context(), task, uint64(seq), act)
		if aerr != nil {
			writeErr(w, mapGRPC(aerr))
			return
		}
		s.pushFrame(ss)
		if ack.ErrorCode != "" && !ack.Applied && ack.State != browserv1.SessionState_SESSION_STATE_AWAITING_APPROVAL {
			writeErr(w, we(ack.ErrorCode, ack.ErrorMessage, 400))
			return
		}
		writeJSON(w, 200, map[string]any{
			"applied": ack.Applied, "duplicate": ack.Duplicate,
			"snapshotVersion": ack.SnapshotVersion, "state": ack.State.String(),
		})
	})
}

func (s *Service) projectionSession(r *http.Request, token string) (*sess, *commonv1.TaskRef, error) {
	id := strings.ToLower(r.PathValue("id"))
	if !sessionUUID.MatchString(id) {
		return nil, nil, we("INVALID_SESSION", "A valid UUID session ID is required.", 400)
	}
	if !checkCap(token, id, r.URL.Query().Get("t")) {
		return nil, nil, we("UNAUTHORIZED", "Projection token is required.", 401)
	}
	return s.sessionFromPath(r)
}

func checkCap(secret, sid, got string) bool {
	want := CapToken(secret, sid)
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func writeSSE(w http.ResponseWriter, fl http.Flusher, f *browserv1.MaskedDomFrame) {
	if f == nil {
		return
	}
	var ev map[string]any
	_ = json.Unmarshal(f.RrwebEvent, &ev)
	payload, _ := json.Marshal(map[string]any{
		"kind":     f.Kind,
		"version":  f.SnapshotVersion,
		"html":     ev["html"],
		"url":      ev["url"],
		"title":    ev["title"],
		"event":    ev,
		"degraded": f.Degraded,
	})
	_, _ = w.Write([]byte("data: "))
	_, _ = w.Write(payload)
	_, _ = w.Write([]byte("\n\n"))
	fl.Flush()
}

func (s *Service) captureFrame(ss *sess) *browserv1.MaskedDomFrame {
	if ss == nil || ss.page == nil {
		return &browserv1.MaskedDomFrame{Kind: "full_snapshot"}
	}
	html, err := ss.page.HTML(context.Background())
	if err != nil {
		html = ""
	}
	maps := s.mappings(ss.task)
	masked := swap.Replace(html, maps, swap.Tokenize)
	url := swap.Replace(ss.page.URL(), maps, swap.Tokenize)
	title := swap.Replace(ss.page.Title(), maps, swap.Tokenize)
	degraded := false
	if s.Scanner != nil {
		if hits := s.Scanner.ScanBytes("projection", []byte(masked+" "+url+" "+title)); len(hits) > 0 {
			masked = "<html><body></body></html>"
			degraded = true
		}
	}
	_ = egresscap.Write(sid(ss.task), "projection", []byte(masked))
	ev, _ := json.Marshal(map[string]any{"html": masked, "url": url, "title": title})
	ss.mu.Lock()
	ss.snapVer++
	ver := ss.snapVer
	ss.mu.Unlock()
	return &browserv1.MaskedDomFrame{
		SnapshotVersion: ver, Kind: "full_snapshot", RrwebEvent: ev, Degraded: degraded,
	}
}

func (s *Service) pushFrame(ss *sess) {
	if ss == nil {
		return
	}
	f := s.captureFrame(ss)
	ss.mu.Lock()
	subs := append([]chan *browserv1.MaskedDomFrame(nil), ss.frameSubs...)
	ss.mu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- f:
		default:
		}
	}
}

func (ss *sess) subscribe() (<-chan *browserv1.MaskedDomFrame, func()) {
	ch := make(chan *browserv1.MaskedDomFrame, 8)
	ss.mu.Lock()
	ss.frameSubs = append(ss.frameSubs, ch)
	ss.mu.Unlock()
	return ch, func() {
		ss.mu.Lock()
		defer ss.mu.Unlock()
		out := ss.frameSubs[:0]
		for _, c := range ss.frameSubs {
			if c != ch {
				out = append(out, c)
			}
		}
		ss.frameSubs = out
	}
}
