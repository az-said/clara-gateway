package imessage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSignVerifyAndRegistry(t *testing.T) {
	r := NewRegistry("secret")
	sig := r.Enroll("imessage", "+15555550100", "e-dev")
	if !Verify("secret", "imessage", "+15555550100", "e-dev", sig) {
		t.Fatal("verify")
	}
	emp, ok := r.Lookup("imessage", "+15555550100")
	if !ok || emp != "e-dev" {
		t.Fatal(emp, ok)
	}
}

func TestBlueBubblesSend(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/message/text" {
			t.Errorf("path %s", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		if len(b) == 0 {
			t.Error("empty")
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"status":200}`))
	}))
	t.Cleanup(ts.Close)
	bb := NewBlueBubbles(ts.URL, "pw", "+15555550100")
	id, err := bb.Send(context.Background(), Identity{Address: "+15555550199"}, OutboundMessage{Text: "hello from clara"})
	if err != nil || id == "" {
		t.Fatal(err, id)
	}
}

func TestSendblueSend(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("sb-api-key-id") == "" {
			t.Error("missing key")
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(ts.Close)
	sb := NewSendblue(ts.URL, "kid", "sec", "+15555550100")
	if _, err := sb.Send(context.Background(), Identity{Address: "+15555550199"}, OutboundMessage{Text: "hi"}); err != nil {
		t.Fatal(err)
	}
}
