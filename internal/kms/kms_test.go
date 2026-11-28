package kms

import (
	"bytes"
	"testing"
)

func TestWrapUnwrap(t *testing.T) {
	m := FromEnv()
	plain := []byte("persona-key-32-bytes-minimum!!!!")
	blob, err := m.Wrap(plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(blob, plain) {
		t.Fatal("wrap must change bytes")
	}
	out, err := m.Unwrap(blob)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, plain) {
		t.Fatal(out)
	}
	if _, err := m.Unwrap([]byte("nope")); err == nil {
		t.Fatal("expected unwrap fail")
	}
}

func TestFromEnvInvalidFailsClosed(t *testing.T) {
	t.Setenv("CLARA_KMS_MASTER_KEY", "not-a-hex-key")
	m := FromEnv()
	if _, err := m.Wrap([]byte("persona-key-32-bytes-minimum!!!!")); err == nil {
		t.Fatal("invalid master must not wrap")
	}
}

func TestFromEnvHex(t *testing.T) {
	t.Setenv("CLARA_KMS_MASTER_KEY", "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	a := FromEnv()
	b := FromEnv()
	plain := []byte("same-master-same-unwrap-ok!!!!!!")
	blob, err := a.Wrap(plain)
	if err != nil {
		t.Fatal(err)
	}
	out, err := b.Unwrap(blob)
	if err != nil || !bytes.Equal(out, plain) {
		t.Fatalf("%v %q", err, out)
	}
}
