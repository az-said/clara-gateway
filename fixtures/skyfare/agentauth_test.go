package skyfare

import (
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/az-said/clara-gateway/internal/agentauth"
)

// TestMerchantVerifiesAgentSignature is what a TAP-verifying merchant sees
// from clara-browser (ADR 0039): verified browse, verified payer at /payment,
// and rejection of replay, wrong tag, and untrusted keys.
func TestMerchantVerifiesAgentSignature(t *testing.T) {
	pub, prv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	k := &agentauth.Key{ID: "test-registered-key", Profile: agentauth.VisaTAP, Pub: pub, Prv: prv}
	srv := NewServer(Options{})
	srv.TrustAgentKey(k.ID, k.Pub)
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	// One request per send: /payment redirects to /login, and a followed
	// redirect would replay the same signature over a different path.
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(h map[string]string, path string) {
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		for name, v := range h {
			req.Header.Set(name, v)
		}
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	sign := func(key *agentauth.Key, in agentauth.Intent, path string) map[string]string {
		h, err := key.Sign(in, ts.URL+path, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return h
	}

	browse := sign(k, agentauth.Browse, "/flights")
	send(browse, "/flights")
	send(browse, "/flights") // replay
	send(sign(k, agentauth.Pay, "/payment"), "/payment")
	send(sign(k, agentauth.Pay, "/flights"), "/flights") // payer tag off checkout
	other, _ := agentauth.Generate()
	send(sign(other, agentauth.Browse, "/flights"), "/flights") // not in directory

	want := []struct{ verified, tag string }{
		{"true", agentauth.TagBrowse},
		{"false", ""},
		{"true", agentauth.TagPay},
		{"false", ""},
		{"false", ""},
	}
	hits := srv.AgentHits()
	if len(hits) != len(want) {
		t.Fatalf("hits: %v", hits)
	}
	for i, w := range want {
		if hits[i]["verified"] != w.verified || hits[i]["tag"] != w.tag {
			t.Errorf("hit %d: want %+v, got %v", i, w, hits[i])
		}
	}
}
