// Package whatsapp is the WhatsApp Cloud API channel (Phase 5).
package whatsapp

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

type Cloud struct {
	Base        string // Graph API host, overridable in tests
	PhoneID     string
	AccessToken string
	VerifyToken string
	HTTP        *http.Client
}

func New(phoneID, access, verify string) *Cloud {
	return &Cloud{
		Base: "https://graph.facebook.com/v21.0", PhoneID: phoneID,
		AccessToken: access, VerifyToken: verify,
		HTTP: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Cloud) Send(ctx context.Context, to, text string) error {
	body, _ := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"to":                strings.TrimPrefix(to, "+"),
		"type":              "text",
		"text":              map[string]string{"body": text},
	})
	url := c.Base + "/" + c.PhoneID + "/messages"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("whatsapp %d: %s", resp.StatusCode, raw)
	}
	return nil
}

func (c *Cloud) client() *http.Client {
	if c.HTTP == nil {
		c.HTTP = http.DefaultClient
	}
	return c.HTTP
}

// ParseInbound extracts from/text from a Cloud API webhook payload.
func ParseInbound(body []byte) (from, text string, ok bool) {
	var payload struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Messages []struct {
						From string `json:"from"`
						Text struct {
							Body string `json:"body"`
						} `json:"text"`
					} `json:"messages"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", false
	}
	for _, e := range payload.Entry {
		for _, ch := range e.Changes {
			for _, m := range ch.Value.Messages {
				if m.From != "" {
					if !strings.HasPrefix(m.From, "+") {
						m.From = "+" + m.From
					}
					return m.From, m.Text.Body, true
				}
			}
		}
	}
	return "", "", false
}
