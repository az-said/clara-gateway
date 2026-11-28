package generic

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/az-said/clara-gateway/internal/seed"
)

func TestOpenAICompletesMaskedPrompt(t *testing.T) {
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cmpl-1",
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": "DONE: booked SF101 for " + seed.PersonaName}},
			},
		})
	}))
	t.Cleanup(srv.Close)
	cli := &OpenAI{Base: srv.URL, Key: "sk-test", DLP: func([]byte) error { return nil }}
	id, err := cli.Start(t.Context(), "book SF101 for "+seed.PersonaName)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := cli.Events(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	text := <-ch
	if !strings.HasPrefix(text, "DONE:") {
		t.Fatalf("%q", text)
	}
	if !strings.Contains(string(got), seed.PersonaName) {
		t.Fatal("persona missing from openai request")
	}
}

func TestAGUIAndA2A(t *testing.T) {
	agui := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"TEXT_MESSAGE_CONTENT\",\"delta\":\"DONE: ok\"}\n\n")
		_, _ = io.WriteString(w, "data: {\"type\":\"RUN_FINISHED\"}\n\n")
	}))
	t.Cleanup(agui.Close)
	a2a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": 1,
			"result": map[string]any{"parts": []map[string]string{{"text": "DONE: a2a"}}},
		})
	}))
	t.Cleanup(a2a.Close)
	out, err := (&AGUI{Base: agui.URL}).Run(t.Context(), "book")
	if err != nil || !strings.Contains(out, "DONE:") {
		t.Fatalf("agui %q %v", out, err)
	}
	out, err = (&A2A{Base: a2a.URL}).Send(t.Context(), "book")
	if err != nil || out != "DONE: a2a" {
		t.Fatalf("a2a %q %v", out, err)
	}
}

func TestDLPBlocksBeforeSend(t *testing.T) {
	cli := &OpenAI{Base: "http://127.0.0.1:1", DLP: func([]byte) error {
		return errDLP
	}}
	if _, err := cli.Start(t.Context(), "x"); err != errDLP {
		t.Fatalf("%v", err)
	}
}

type dlpErr struct{}

func (dlpErr) Error() string { return "DLP_BLOCK" }

var errDLP = dlpErr{}
