package allowlist

import "testing"

func TestAllowsFixtureLoopbackAndBlocksOthers(t *testing.T) {
	l := New([]string{"127.0.0.1", "localhost", "skyfare.test"})
	ok, _ := l.AllowsURL("http://127.0.0.1:8099/login")
	if !ok {
		t.Fatal("loopback fixture should be allowed when listed")
	}
	ok, code := l.AllowsURL("https://evil.example/deals")
	if ok || code != "BLOCKED_URL" {
		t.Fatalf("got ok=%v code=%s", ok, code)
	}
	ok, _ = l.AllowsURL("javascript:alert(1)")
	if ok {
		t.Fatal("javascript: must be denied")
	}
}

func TestSuffixMatch(t *testing.T) {
	l := New([]string{"skyfare.test"})
	ok, _ := l.AllowsURL("https://www.skyfare.test/")
	if !ok {
		t.Fatal("suffix should match")
	}
}
