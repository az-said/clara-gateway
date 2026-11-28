// Package domains holds placeholder public hosts (Q4) as configuration,
// not scattered constants (ADR 0037). Railway endpoints replace the
// defaults via CLARA_SECURE_ORIGIN and CLARA_RELAY_DOMAIN without a code change.
package domains

import (
	"os"
	"strings"
)

const (
	// DefaultSecureOrigin is the agent-facing projection host until Q4.
	DefaultSecureOrigin = "https://secure.clara.example"
	// DefaultRelayDomain is the decoy-inbox domain until Q4.
	DefaultRelayDomain = "relay.clara.example"
)

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// SecureOrigin is the projection / Signature-Agent origin (no trailing slash).
func SecureOrigin() string {
	return strings.TrimRight(env("CLARA_SECURE_ORIGIN", DefaultSecureOrigin), "/")
}

// RelayDomain is the decoy email domain (no leading @).
func RelayDomain() string {
	d := env("CLARA_RELAY_DOMAIN", DefaultRelayDomain)
	return strings.TrimPrefix(strings.TrimSpace(d), "@")
}
