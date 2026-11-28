// Package agentauth is Clara's signed merchant-facing identity (ADR 0034, 0039).
// One RFC 9421 signature per merchant-bound request, in one of three profiles:
// Web Bot Auth (default), Visa TAP, or Mastercard Agent Pay. The network
// profiles only differ from each other in which directory holds the key.
package agentauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/az-said/clara-gateway/internal/domains"
)

// Profile selects the calling convention (CLARA_AGENT_IDENTITY).
type Profile string

const (
	WebBotAuth   Profile = "web-bot-auth"
	VisaTAP      Profile = "visa-tap"
	MastercardAP Profile = "mastercard-agent-pay"
)

// Intent is what the agent is doing when the request leaves the browser.
type Intent int

const (
	Browse Intent = iota
	Pay
)

const (
	TagWebBotAuth = "web-bot-auth"
	TagBrowse     = "agent-browser-auth"
	TagPay        = "agent-payer-auth"

	// Window is the TAP reference validity window; Verify rejects longer.
	Window = 8 * time.Minute
)

// Key is an Ed25519 keypair under a profile. Network profiles load a
// registered key; Web Bot Auth may generate an ephemeral one.
type Key struct {
	ID      string
	Profile Profile
	Pub     ed25519.PublicKey
	Prv     ed25519.PrivateKey
}

// Generate is an ephemeral Web Bot Auth key; keyid is its JWK thumbprint.
func Generate() (*Key, error) {
	pub, prv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Key{ID: Thumbprint(pub), Profile: WebBotAuth, Pub: pub, Prv: prv}, nil
}

// FromEnv loads the configured profile. A network profile without its
// registered keyid and key file is an error, never a downgrade (fail closed).
func FromEnv() (*Key, error) {
	p := Profile(strings.TrimSpace(os.Getenv("CLARA_AGENT_IDENTITY")))
	switch p {
	case "", WebBotAuth:
		return Generate()
	case VisaTAP, MastercardAP:
	default:
		return nil, fmt.Errorf("agentauth: unknown CLARA_AGENT_IDENTITY %q", p)
	}
	id := strings.TrimSpace(os.Getenv("CLARA_AGENT_KEYID"))
	path := strings.TrimSpace(os.Getenv("CLARA_AGENT_KEY_FILE"))
	if id == "" || path == "" {
		return nil, fmt.Errorf("agentauth: %s needs CLARA_AGENT_KEYID and CLARA_AGENT_KEY_FILE", p)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("agentauth: read key file: %w", err)
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("agentauth: key file must be a base64 Ed25519 seed")
	}
	prv := ed25519.NewKeyFromSeed(seed)
	return &Key{ID: id, Profile: p, Pub: prv.Public().(ed25519.PublicKey), Prv: prv}, nil
}

// Thumbprint is the RFC 7638 JWK thumbprint of an Ed25519 public key.
func Thumbprint(pub ed25519.PublicKey) string {
	jwk := `{"crv":"Ed25519","kty":"OKP","x":"` + base64.RawURLEncoding.EncodeToString(pub) + `"}`
	sum := sha256.Sum256([]byte(jwk))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (k *Key) label() string {
	if k.Profile == WebBotAuth {
		return "sig1"
	}
	return "sig2"
}

func (k *Key) tag(in Intent) string {
	if k.Profile == WebBotAuth {
		return TagWebBotAuth
	}
	if in == Pay {
		return TagPay
	}
	return TagBrowse
}

// Sign returns the headers for a request to rawURL. Only host, path and
// signature params are covered — never PII.
func (k *Key) Sign(in Intent, rawURL string, now time.Time) (map[string]string, error) {
	if k == nil || k.Prv == nil {
		return nil, fmt.Errorf("agentauth: no signing key")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("agentauth: bad url")
	}
	nb := make([]byte, 32)
	if _, err := rand.Read(nb); err != nil {
		return nil, err
	}
	created := now.Unix()
	params := fmt.Sprintf(`("@authority" "@path");created=%d;expires=%d;keyid="%s";alg="ed25519";nonce="%s";tag="%s"`,
		created, created+int64(Window/time.Second), k.ID, base64.StdEncoding.EncodeToString(nb), k.tag(in))
	sig := ed25519.Sign(k.Prv, []byte(signatureBase(u.Host, path(u), params)))
	h := map[string]string{
		"Signature-Input": k.label() + "=" + params,
		"Signature":       k.label() + "=:" + base64.StdEncoding.EncodeToString(sig) + ":",
	}
	if k.Profile == WebBotAuth {
		h["Signature-Agent"] = strconv.Quote(domains.SecureOrigin())
	}
	return h, nil
}

func path(u *url.URL) string {
	if p := u.EscapedPath(); p != "" {
		return p
	}
	return "/"
}

func signatureBase(authority, path, params string) string {
	return strings.Join([]string{
		`"@authority": ` + strings.ToLower(authority),
		`"@path": ` + path,
		`"@signature-params": ` + params,
	}, "\n")
}
