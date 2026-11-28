package agentauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var t0 = time.Unix(1_700_000_000, 0)

func hdr(m map[string]string) http.Header {
	h := http.Header{}
	for k, v := range m {
		h.Set(k, v)
	}
	return h
}

func dir(k *Key) Lookup {
	return func(id string) (ed25519.PublicKey, bool) {
		if id == k.ID {
			return k.Pub, true
		}
		return nil, false
	}
}

func networkKey(t *testing.T, p Profile) *Key {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "agent.key")
	if err := os.WriteFile(f, []byte(base64.StdEncoding.EncodeToString(seed)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLARA_AGENT_IDENTITY", string(p))
	t.Setenv("CLARA_AGENT_KEYID", "test-registered-key")
	t.Setenv("CLARA_AGENT_KEY_FILE", f)
	k, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestWebBotAuthDefault(t *testing.T) {
	t.Setenv("CLARA_SECURE_ORIGIN", "")
	t.Setenv("CLARA_AGENT_IDENTITY", "")
	k, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	h, err := k.Sign(Browse, "http://127.0.0.1:8099/login", t0)
	if err != nil {
		t.Fatal(err)
	}
	if h["Signature-Agent"] != `"https://secure.clara.example"` || !strings.Contains(h["Signature-Input"], `tag="web-bot-auth"`) || k.ID != Thumbprint(k.Pub) {
		t.Fatalf("%v", h)
	}
	if _, err := Verify(hdr(h), "127.0.0.1:8099", "/login", t0, dir(k), NewNonces(), TagWebBotAuth); err != nil {
		t.Fatal(err)
	}
}

func TestSignatureAgentFromEnv(t *testing.T) {
	t.Setenv("CLARA_SECURE_ORIGIN", "https://proj.example.test")
	k, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := k.Sign(Browse, "http://127.0.0.1:8099/login", t0)
	if h["Signature-Agent"] != `"https://proj.example.test"` {
		t.Fatalf("%v", h)
	}
}

func TestNetworkProfilesTagByIntent(t *testing.T) {
	for _, p := range []Profile{VisaTAP, MastercardAP} {
		k := networkKey(t, p)
		n := NewNonces()
		b, err := k.Sign(Browse, "https://merchant.test/flights?q=1", t0)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := b["Signature-Agent"]; ok || !strings.HasPrefix(b["Signature-Input"], "sig2=") {
			t.Fatalf("%s: %v", p, b)
		}
		r, err := Verify(hdr(b), "merchant.test", "/flights", t0, dir(k), n, TagBrowse, TagPay)
		if err != nil || r.Tag != TagBrowse || r.KeyID != "test-registered-key" || r.Expires-r.Created != 480 {
			t.Fatalf("%s browse: %v %+v", p, err, r)
		}
		pay, _ := k.Sign(Pay, "https://merchant.test/payment", t0)
		if _, err := Verify(hdr(pay), "merchant.test", "/payment", t0, dir(k), n, TagPay); err != nil {
			t.Fatalf("%s pay: %v", p, err)
		}
		if _, err := Verify(hdr(b), "merchant.test", "/flights", t0, dir(k), NewNonces(), TagPay); err == nil {
			t.Fatalf("%s: browse tag accepted at checkout", p)
		}
	}
}

func TestNetworkProfileFailsClosed(t *testing.T) {
	t.Setenv("CLARA_AGENT_IDENTITY", string(VisaTAP))
	t.Setenv("CLARA_AGENT_KEYID", "")
	t.Setenv("CLARA_AGENT_KEY_FILE", "")
	if k, err := FromEnv(); err == nil || k != nil {
		t.Fatal("visa-tap without a registered key must not produce a key")
	}
	t.Setenv("CLARA_AGENT_IDENTITY", "made-up")
	if _, err := FromEnv(); err == nil {
		t.Fatal("unknown profile accepted")
	}
}

func TestVerifyRejects(t *testing.T) {
	k := networkKey(t, VisaTAP)
	other, _ := Generate()
	h, _ := k.Sign(Browse, "https://merchant.test/flights", t0)
	n := NewNonces()
	cases := map[string]func() error{
		"wrong path": func() error {
			_, err := Verify(hdr(h), "merchant.test", "/deals", t0, dir(k), NewNonces(), TagBrowse)
			return err
		},
		"wrong host": func() error {
			_, err := Verify(hdr(h), "evil.test", "/flights", t0, dir(k), NewNonces(), TagBrowse)
			return err
		},
		"unknown key": func() error {
			_, err := Verify(hdr(h), "merchant.test", "/flights", t0, dir(other), NewNonces(), TagBrowse)
			return err
		},
		"expired": func() error {
			_, err := Verify(hdr(h), "merchant.test", "/flights", t0.Add(Window+time.Second), dir(k), NewNonces(), TagBrowse)
			return err
		},
		"replay": func() error {
			if _, err := Verify(hdr(h), "merchant.test", "/flights", t0, dir(k), n, TagBrowse); err != nil {
				t.Fatalf("first use rejected: %v", err)
			}
			_, err := Verify(hdr(h), "merchant.test", "/flights", t0, dir(k), n, TagBrowse)
			return err
		},
		"tampered params": func() error {
			bad := hdr(h)
			bad.Set("Signature-Input", strings.Replace(h["Signature-Input"], TagBrowse, TagPay, 1))
			_, err := Verify(bad, "merchant.test", "/flights", t0, dir(k), NewNonces(), TagPay)
			return err
		},
		"unsigned": func() error {
			_, err := Verify(http.Header{}, "merchant.test", "/flights", t0, dir(k), NewNonces(), TagBrowse)
			return err
		},
	}
	for name, f := range cases {
		if f() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
