// Package kms is the local envelope-encryption stand-in (ADR 0012 / 0038).
// Production swaps the master for a KMS/HSM wrap. Never commit the key.
package kms

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// Master is an AES-256-GCM key. Empty env → process-ephemeral key (tests, Clara).
type Master struct {
	key []byte
}

func FromEnv() *Master {
	raw := strings.TrimSpace(os.Getenv("CLARA_KMS_MASTER_KEY"))
	if raw == "" {
		k := make([]byte, 32)
		_, _ = rand.Read(k)
		return &Master{key: k}
	}
	b, err := hex.DecodeString(raw)
	if err != nil || len(b) != 32 {
		// Fail closed: a set-but-invalid master must not become a random key.
		return &Master{}
	}
	return &Master{key: b}
}

func (m *Master) Wrap(plain []byte) ([]byte, error) {
	if m == nil || len(m.key) != 32 {
		return nil, fmt.Errorf("kms: no master")
	}
	if len(plain) == 0 {
		return nil, nil
	}
	block, err := aes.NewCipher(m.key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append(nonce, aead.Seal(nil, nonce, plain, nil)...), nil
}

func (m *Master) Unwrap(blob []byte) ([]byte, error) {
	if m == nil || len(m.key) != 32 {
		return nil, fmt.Errorf("kms: no master")
	}
	if len(blob) == 0 {
		return nil, fmt.Errorf("kms: empty blob")
	}
	block, err := aes.NewCipher(m.key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := aead.NonceSize()
	if len(blob) < ns {
		return nil, fmt.Errorf("kms: short blob")
	}
	return aead.Open(nil, blob[:ns], blob[ns:], nil)
}
