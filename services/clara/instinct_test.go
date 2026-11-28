package clara

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	mockagent "github.com/az-said/clara-gateway/fixtures/mock-agent"
	commonv1 "github.com/az-said/clara-gateway/gen/go/clara/common/v1"
	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/services/browser"
	"github.com/az-said/clara-gateway/services/gateway/channels/imessage"
)

func TestInstinctDriverSkyfare(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLARA_EGRESS_CAPTURE_DIR", dir)
	st, err := Start(Options{FakeBrowser: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)

	set, err := canary.Load(seed.CanariesPath())
	if err != nil {
		t.Fatal(err)
	}
	realName := ""
	for _, c := range set.Items {
		if c.Type == canary.TypePersonName {
			realName = c.Value
			break
		}
	}
	sent := make(chan []byte, 1)
	bb := newBB(t, sent)
	st.Router.Instinct = bb
	st.Router.InstinctTo = imessage.Identity{Address: "+15550002222"}
	st.Router.InstinctWait = 8 * time.Second

	errCh := make(chan error, 1)
	go func() {
		raw := <-sent
		text := bbMessage(raw)
		var errs []string
		if !strings.Contains(text, "<duo_instructions>") {
			errs = append(errs, "visible instructions missing")
		}
		if !strings.Contains(text, "/s/") {
			errs = append(errs, "projection URL missing")
		}
		if strings.Contains(text, realName) {
			errs = append(errs, "I1: canary in instinct prompt")
		}
		if !strings.Contains(text, seed.PersonaName) {
			errs = append(errs, "persona missing from instinct prompt")
		}
		sc := canary.NewScanner(set)
		if hits := sc.ScanBytes("instinct-prompt", []byte(text)); len(hits) > 0 {
			errs = append(errs, "canary in instinct prompt")
		}
		if proj := projectionFrom(text); proj != "" {
			resp, err := http.Get(proj)
			if err == nil {
				b, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if hits := sc.ScanBytes("projection-html", b); len(hits) > 0 {
					errs = append(errs, "canary in viewer")
				}
			}
		}
		bb.PushInbound(imessage.InboundEvent{
			From: st.Router.InstinctTo,
			Text: "DONE: booked SF101 for " + seed.PersonaName + ". Confirmation 97XNVU.",
		})
		if len(errs) > 0 {
			errCh <- errorsJoin(errs)
			return
		}
		errCh <- nil
	}()

	task := postChat(t, st, "/instinct book SF101 NYC to London for "+realName)
	id, _ := task["task_id"].(string)
	if id == "" {
		t.Fatalf("%v", task)
	}
	if waitState(t, st, id, "COMPLETED", 8*time.Second) != "COMPLETED" {
		t.Fatalf("state not completed: %v", getJSON(t, st, "/v1/tasks/"+id))
	}
	proj, _ := getJSON(t, st, "/v1/tasks/"+id)["projection_url"].(string)
	if !strings.Contains(proj, "/s/"+id) {
		t.Fatalf("projection_url %q", proj)
	}
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
}

func TestInstinctQuestionRelay(t *testing.T) {
	st, err := Start(Options{FakeBrowser: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	sent := make(chan []byte, 4)
	bb := newBB(t, sent)
	st.Router.Instinct = bb
	st.Router.InstinctTo = imessage.Identity{Address: "+15550002222"}
	st.Router.InstinctWait = 8 * time.Second

	go func() {
		<-sent
		bb.PushInbound(imessage.InboundEvent{From: st.Router.InstinctTo, Text: "What is the company name?"})
		<-sent
		bb.PushInbound(imessage.InboundEvent{From: st.Router.InstinctTo, Text: "DONE: booked."})
	}()

	task := postChat(t, st, "/instinct book SF101")
	id, _ := task["task_id"].(string)
	if waitState(t, st, id, "AWAITING_USER", 5*time.Second) != "AWAITING_USER" {
		t.Fatalf("expected question, got %v", getJSON(t, st, "/v1/tasks/"+id))
	}
	_, err = st.Router.SendMessage(t.Context(), &routerv1.SendMessageRequest{
		Ref:  &commonv1.TaskRef{TaskId: id, SessionId: id, Tenant: &commonv1.TenantRef{TenantId: "dev"}},
		Text: "Acme Corp",
	})
	if err != nil {
		t.Fatal(err)
	}
	if waitState(t, st, id, "COMPLETED", 5*time.Second) != "COMPLETED" {
		t.Fatal("did not complete after answer")
	}
}

func TestInstinctSkyfareChromeStandIn(t *testing.T) {
	if os.Getenv("CLARA_SKIP_BROWSER") != "" {
		t.Skip("CLARA_SKIP_BROWSER")
	}
	if !browser.ChromeAvailable() {
		t.Skip("no Chrome/Chromium")
	}
	dir := t.TempDir()
	t.Setenv("CLARA_EGRESS_CAPTURE_DIR", dir)
	st, err := Start(Options{FakeBrowser: false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	sent := make(chan []byte, 1)
	bb := newBB(t, sent)
	st.Router.Instinct = bb
	st.Router.InstinctTo = imessage.Identity{Address: "+15550002222"}
	st.Router.InstinctWait = 90 * time.Second

	errCh := make(chan error, 1)
	go func() {
		raw := <-sent
		sid := sessionFromPrompt(bbMessage(raw))
		ag := mockagent.Client{
			Base: st.Worker.URL, Token: WorkerToken,
			Session: sid, Fixture: st.Fix.URL, NoCreate: true,
		}
		if err := ag.Book(t.Context()); err != nil {
			errCh <- err
			bb.PushInbound(imessage.InboundEvent{From: st.Router.InstinctTo, Text: "DONE: failed."})
			return
		}
		bb.PushInbound(imessage.InboundEvent{
			From: st.Router.InstinctTo,
			Text: "DONE: booked SF101 for " + seed.PersonaName + ".",
		})
		errCh <- nil
	}()

	task := postChat(t, st, "/instinct book SF101")
	id, _ := task["task_id"].(string)
	if waitState(t, st, id, "COMPLETED", 90*time.Second) != "COMPLETED" {
		t.Fatalf("state %v", getJSON(t, st, "/v1/tasks/"+id))
	}
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
}

func newBB(t *testing.T, sent chan []byte) *imessage.BlueBubbles {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent <- b
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"status":200}`))
	}))
	t.Cleanup(srv.Close)
	return imessage.NewBlueBubbles(srv.URL, "pw", "+15550001111")
}

func waitState(t *testing.T, st *Stack, id, want string, d time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(d)
	var state string
	for time.Now().Before(deadline) {
		got := getJSON(t, st, "/v1/tasks/"+id)
		state, _ = got["state"].(string)
		if state == want || state == "FAILED" || state == "CANCELLED" {
			return state
		}
		time.Sleep(40 * time.Millisecond)
	}
	return state
}

func bbMessage(raw []byte) string {
	var wrap struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &wrap) != nil {
		return string(raw)
	}
	return wrap.Message
}

func projectionFrom(raw string) string {
	i := strings.Index(raw, "http://")
	if i < 0 {
		i = strings.Index(raw, "https://")
	}
	if i < 0 {
		return ""
	}
	rest := raw[i:]
	if j := strings.IndexAny(rest, " \n\"\\"); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func sessionFromPrompt(raw string) string {
	i := strings.Index(raw, "/s/")
	if i < 0 {
		return ""
	}
	rest := raw[i+3:]
	if j := strings.IndexAny(rest, "? \n\"\\"); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func errorsJoin(ss []string) error {
	return fmt.Errorf("%s", strings.Join(ss, "; "))
}
