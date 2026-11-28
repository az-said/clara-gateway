// Package allowlist is the per-task egress host check (ADR 0022).
package allowlist

import (
	"net"
	"net/url"
	"strings"
)

// List is a set of host patterns ("skyfare.test", "*.skyfare.test", "127.0.0.1").
type List struct {
	hosts []string
}

func New(hosts []string) *List {
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		h = strings.TrimPrefix(h, "http://")
		h = strings.TrimPrefix(h, "https://")
		if i := strings.IndexByte(h, '/'); i >= 0 {
			h = h[:i]
		}
		if h == "" {
			continue
		}
		out = append(out, h)
	}
	return &List{hosts: out}
}

func (l *List) Hosts() []string { return append([]string(nil), l.hosts...) }

// AllowsURL reports whether agent navigation to raw is permitted.
func (l *List) AllowsURL(raw string) (bool, string) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false, "BLOCKED_URL"
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return false, "BLOCKED_URL"
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false, "BLOCKED_URL"
	}
	if l == nil || !l.allowsHost(host) {
		return false, "BLOCKED_URL"
	}
	port := u.Port()
	if port == "" {
		return true, ""
	}
	loopback := isLoopback(host)
	if loopback {
		return true, ""
	}
	if port == "80" || port == "443" {
		return true, ""
	}
	return false, "BLOCKED_URL"
}

func (l *List) allowsHost(host string) bool {
	for _, p := range l.hosts {
		if hostAllowed(host, p) {
			return true
		}
	}
	return false
}

func hostAllowed(host, pattern string) bool {
	pattern = strings.ToLower(pattern)
	if strings.HasPrefix(pattern, "*.") {
		suf := pattern[1:] // .example.com
		return strings.HasSuffix(host, suf) || host == strings.TrimPrefix(pattern, "*.")
	}
	if host == pattern {
		return true
	}
	if strings.HasSuffix(host, "."+pattern) {
		return true
	}
	return false
}

func isLoopback(host string) bool {
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// HostOf returns the hostname of a URL, or empty.
func HostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
