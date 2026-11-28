package domains

import "testing"

func TestDefaults(t *testing.T) {
	t.Setenv("CLARA_SECURE_ORIGIN", "")
	t.Setenv("CLARA_RELAY_DOMAIN", "")
	if SecureOrigin() != DefaultSecureOrigin {
		t.Fatalf("secure %q", SecureOrigin())
	}
	if RelayDomain() != DefaultRelayDomain {
		t.Fatalf("relay %q", RelayDomain())
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("CLARA_SECURE_ORIGIN", "https://secure.example.test/")
	t.Setenv("CLARA_RELAY_DOMAIN", "@inbox.example.test")
	if SecureOrigin() != "https://secure.example.test" {
		t.Fatalf("secure %q", SecureOrigin())
	}
	if RelayDomain() != "inbox.example.test" {
		t.Fatalf("relay %q", RelayDomain())
	}
}
