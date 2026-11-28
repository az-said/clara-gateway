package whatsapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseInbound(t *testing.T) {
	from, text, ok := ParseInbound([]byte(`{"entry":[{"changes":[{"value":{"messages":[{"from":"15555550100","text":{"body":"/openmuse hi"}}]}}]}]}`))
	if !ok || from != "+15555550100" || text != "/openmuse hi" {
		t.Fatalf("%s %q %v", from, text, ok)
	}
}

func TestCloudSend(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Error(r.Header.Get("Authorization"))
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.1"}]}`))
	}))
	t.Cleanup(ts.Close)
	c := New("123", "tok", "verify")
	c.Base = ts.URL
	if err := c.Send(context.Background(), "+15555550100", "ok"); err != nil {
		t.Fatal(err)
	}
}
