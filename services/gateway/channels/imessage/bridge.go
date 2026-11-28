// Package imessage is the IMessageBridge (ADR 0010, 0028).
package imessage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// Identity is a phone number or Apple ID the bridge sends as / from.
type Identity struct {
	Address string // E.164
	GUID    string // BlueBubbles chatGuid, optional
}

type Attachment struct {
	Filename string
	MIME     string
	Bytes    []byte
}

type OutboundMessage struct {
	Text        string
	Attachments []Attachment
}

type InboundEvent struct {
	From      Identity
	Text      string
	MessageID string
}

type MessageID string

// Bridge is BlueBubbles or Sendblue; nothing above this knows which.
type Bridge interface {
	Send(ctx context.Context, to Identity, msg OutboundMessage) (MessageID, error)
	Events(ctx context.Context) (<-chan InboundEvent, error)
	Identity() Identity
}

// Sign binds a channel address to an employee (gateway enrolment).
func Sign(secret, channel, address, employeeID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(channel + "|" + address + "|" + employeeID))
	return hex.EncodeToString(mac.Sum(nil))
}

func Verify(secret, channel, address, employeeID, sig string) bool {
	want := Sign(secret, channel, address, employeeID)
	return hmac.Equal([]byte(want), []byte(sig))
}

// Registry maps enrolled channel addresses to employees.
type Registry struct {
	Secret string
	bound  map[string]string // channel|address -> employeeID
}

func NewRegistry(secret string) *Registry {
	if secret == "" {
		secret = "clara-demo-channel-secret"
	}
	return &Registry{Secret: secret, bound: map[string]string{}}
}

func (r *Registry) Enroll(channel, address, employeeID string) string {
	if r.bound == nil {
		r.bound = map[string]string{}
	}
	r.bound[channel+"|"+address] = employeeID
	return Sign(r.Secret, channel, address, employeeID)
}

func (r *Registry) Lookup(channel, address string) (employeeID string, ok bool) {
	employeeID, ok = r.bound[channel+"|"+address]
	return
}
