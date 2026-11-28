package instinct

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/az-said/clara-gateway/services/gateway/channels/imessage"
)

func TestDeliverUsesBridge(t *testing.T) {
	var got string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.WriteHeader(200)
	}))
	t.Cleanup(ts.Close)
	bb := imessage.NewBlueBubbles(ts.URL, "pw", "+15555550100")
	if err := Deliver(context.Background(), bb, imessage.Identity{Address: "+15555550199"}, "book SF101 for Dana Cohen"); err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Fatal("bridge not called")
	}
}
