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

// BlueBubbles talks to a self-hosted BlueBubbles server (ADR 0028 PoC).
type BlueBubbles struct {
	Base     string
	Password string
	From     Identity
	HTTP     *http.Client
	inbox    chan InboundEvent
}

func NewBlueBubbles(base, password, from string) *BlueBubbles {
	return &BlueBubbles{
		Base:     strings.TrimRight(base, "/"),
		Password: password,
		From:     Identity{Address: from},
		HTTP:     &http.Client{Timeout: 15 * time.Second},
		inbox:    make(chan InboundEvent, 16),
	}
}

func (b *BlueBubbles) Identity() Identity { return b.From }

func (b *BlueBubbles) Send(ctx context.Context, to Identity, msg OutboundMessage) (MessageID, error) {
	guid := to.GUID
	if guid == "" {
		guid = "iMessage;-;" + to.Address
	}
	body, _ := json.Marshal(map[string]any{
		"chatGuid": guid,
		"tempGuid": fmt.Sprintf("temp-%d", time.Now().UnixNano()),
		"message":  msg.Text,
		"method":   "private-api",
	})
	url := b.Base + "/api/v1/message/text?password=" + b.Password
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("bluebubbles %d: %s", resp.StatusCode, raw)
	}
	return MessageID(fmt.Sprintf("bb-%d", time.Now().UnixNano())), nil
}

func (b *BlueBubbles) Events(ctx context.Context) (<-chan InboundEvent, error) {
	return b.inbox, nil
}

// PushInbound is used by the gateway webhook and tests.
func (b *BlueBubbles) PushInbound(ev InboundEvent) {
	select {
	case b.inbox <- ev:
	default:
	}
}

func (b *BlueBubbles) client() *http.Client {
	if b.HTTP == nil {
		b.HTTP = http.DefaultClient
	}
	return b.HTTP
}
