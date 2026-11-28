package ratelimit

import (
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	w := New(2, time.Minute)
	if !w.Allow("a") || !w.Allow("a") {
		t.Fatal("first two should pass")
	}
	if w.Allow("a") {
		t.Fatal("third should deny")
	}
	if !w.Allow("b") {
		t.Fatal("other key independent")
	}
}
