package imessage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Sendblue is the hosted-number implementation (production-shaped, ADR 0028).
type Sendblue struct {
	Base      string
	KeyID     string
	SecretKey string
	From      Identity
	HTTP      *http.Client
	inbox     chan InboundEvent
}

func NewSendblue(base, keyID, secret, from string) *Sendblue {
	if base == "" {
		base = "https://api.sendblue.co"
	}
	return &Sendblue{
		Base: strings.TrimRight(base, "/"), KeyID: keyID, SecretKey: secret,
		From: Identity{Address: from}, HTTP: &http.Client{Timeout: 15 * time.Second},
		inbox: make(chan InboundEvent, 16),
	}
}

func (s *Sendblue) Identity() Identity { return s.From }

func (s *Sendblue) Send(ctx context.Context, to Identity, msg OutboundMessage) (MessageID, error) {
	body, _ := json.Marshal(map[string]any{"number": to.Address, "content": msg.Text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Base+"/api/send-message", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("sb-api-key-id", s.KeyID)
	req.Header.Set("sb-api-secret-key", s.SecretKey)
	resp, err := s.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("sendblue %d: %s", resp.StatusCode, raw)
	}
	return MessageID(fmt.Sprintf("sb-%d", time.Now().UnixNano())), nil
}

func (s *Sendblue) Events(ctx context.Context) (<-chan InboundEvent, error) {
	return s.inbox, nil
}

func (s *Sendblue) PushInbound(ev InboundEvent) {
	select {
	case s.inbox <- ev:
	default:
	}
}

func (s *Sendblue) client() *http.Client {
	if s.HTTP == nil {
		s.HTTP = http.DefaultClient
	}
	return s.HTTP
}
