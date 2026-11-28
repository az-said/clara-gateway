package agentauth

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Skew is the clock drift Verify tolerates on created.
const Skew = 60 * time.Second

// Result is what a merchant learns from a valid signature.
type Result struct {
	KeyID   string
	Tag     string
	Created int64
	Expires int64
}

// Lookup resolves a keyid against a key directory (the network registry
// for TAP / Agent Pay, the Signature-Agent directory for Web Bot Auth).
type Lookup func(keyid string) (ed25519.PublicKey, bool)

// Nonces is a replay cache: a nonce is accepted once until it expires.
type Nonces struct {
	mu   sync.Mutex
	seen map[string]int64
}

func NewNonces() *Nonces { return &Nonces{seen: map[string]int64{}} }

func (n *Nonces) use(nonce string, expires, now int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for k, exp := range n.seen {
		if exp < now {
			delete(n.seen, k)
		}
	}
	if _, ok := n.seen[nonce]; ok {
		return false
	}
	n.seen[nonce] = expires
	return true
}

// Verify checks the request's signature the way a TAP / Agent Pay / Web Bot
// Auth verifier does. tags lists the tags acceptable at this endpoint.
func Verify(h http.Header, authority, path string, now time.Time, lookup Lookup, nonces *Nonces, tags ...string) (*Result, error) {
	in, sigHdr := h.Get("Signature-Input"), h.Get("Signature")
	if in == "" || sigHdr == "" {
		return nil, fmt.Errorf("unsigned")
	}
	label, raw, ok := strings.Cut(in, "=")
	if !ok {
		return nil, fmt.Errorf("malformed Signature-Input")
	}
	sl, sv, ok := strings.Cut(sigHdr, "=")
	if !ok || sl != label || len(sv) < 2 || sv[0] != ':' || sv[len(sv)-1] != ':' {
		return nil, fmt.Errorf("malformed Signature")
	}
	sig, err := base64.StdEncoding.DecodeString(sv[1 : len(sv)-1])
	if err != nil {
		return nil, fmt.Errorf("malformed Signature")
	}
	comps, params, err := parseParams(raw)
	if err != nil {
		return nil, err
	}
	if strings.Join(comps, " ") != "@authority @path" {
		return nil, fmt.Errorf("covered components must be @authority @path")
	}
	if params["alg"] != "ed25519" {
		return nil, fmt.Errorf("alg %q not accepted", params["alg"])
	}
	r := &Result{KeyID: params["keyid"], Tag: params["tag"]}
	if r.Created, err = strconv.ParseInt(params["created"], 10, 64); err != nil {
		return nil, fmt.Errorf("bad created")
	}
	if r.Expires, err = strconv.ParseInt(params["expires"], 10, 64); err != nil {
		return nil, fmt.Errorf("bad expires")
	}
	t := now.Unix()
	switch {
	case r.Created > t+int64(Skew/time.Second):
		return nil, fmt.Errorf("created in the future")
	case t > r.Expires:
		return nil, fmt.Errorf("expired")
	case r.Expires-r.Created > int64(Window/time.Second) || r.Expires <= r.Created:
		return nil, fmt.Errorf("validity window exceeds %s", Window)
	}
	accepted := false
	for _, tg := range tags {
		accepted = accepted || tg == r.Tag
	}
	if !accepted {
		return nil, fmt.Errorf("tag %q not accepted here", r.Tag)
	}
	pub, ok := lookup(r.KeyID)
	if !ok {
		return nil, fmt.Errorf("unknown keyid")
	}
	if !ed25519.Verify(pub, []byte(signatureBase(authority, path, raw)), sig) {
		return nil, fmt.Errorf("bad signature")
	}
	if params["nonce"] == "" || !nonces.use(params["nonce"], r.Expires, t) {
		return nil, fmt.Errorf("nonce missing or replayed")
	}
	return r, nil
}

// parseParams reads `("a" "b");k=v;k="v"` (RFC 8941 inner list + params).
func parseParams(s string) ([]string, map[string]string, error) {
	if !strings.HasPrefix(s, "(") {
		return nil, nil, fmt.Errorf("malformed Signature-Input")
	}
	end := strings.IndexByte(s, ')')
	if end < 0 {
		return nil, nil, fmt.Errorf("malformed Signature-Input")
	}
	var comps []string
	for _, c := range strings.Fields(s[1:end]) {
		uq, err := strconv.Unquote(c)
		if err != nil {
			return nil, nil, fmt.Errorf("malformed component %s", c)
		}
		comps = append(comps, uq)
	}
	params := map[string]string{}
	for _, p := range strings.Split(s[end+1:], ";") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			return nil, nil, fmt.Errorf("malformed param %s", p)
		}
		if strings.HasPrefix(v, `"`) {
			uq, err := strconv.Unquote(v)
			if err != nil {
				return nil, nil, fmt.Errorf("malformed param %s", p)
			}
			v = uq
		}
		if _, dup := params[k]; dup {
			return nil, nil, fmt.Errorf("duplicate param %s", k)
		}
		params[k] = v
	}
	return comps, params, nil
}
