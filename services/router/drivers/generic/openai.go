package generic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// OpenAI is an OpenAI-compatible chat-completions adapter (Phase 7).
type OpenAI struct {
	Base  string
	Key   string
	Model string
	HTTP  *http.Client
	DLP   func([]byte) error

	mu    sync.Mutex
	inbox map[string]chan string
}

func (c *OpenAI) Slug() string { return "openai" }

func (c *OpenAI) client() *http.Client {
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	return c.HTTP
}

func (c *OpenAI) Start(ctx context.Context, maskedPrompt string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model": c.model(),
		"messages": []map[string]string{
			{"role": "system", "content": "You are helping through Clara. Do not request passwords, codes, or card numbers. Reply with DONE: when finished."},
			{"role": "user", "content": maskedPrompt},
		},
	})
	if err := c.scan(body); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("openai %d: %s", resp.StatusCode, raw)
	}
	var out struct {
		ID      string `json:"id"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	text := ""
	if len(out.Choices) > 0 {
		text = out.Choices[0].Message.Content
	}
	id := out.ID
	if id == "" {
		id = fmt.Sprintf("oa-%d", time.Now().UnixNano())
	}
	ch := c.chanFor(id)
	select {
	case ch <- text:
	default:
		ch <- text
	}
	return id, nil
}

func (c *OpenAI) Events(_ context.Context, handle string) (<-chan string, error) {
	return c.chanFor(handle), nil
}

func (c *OpenAI) Send(ctx context.Context, handle, text string) error {
	_, err := c.Start(ctx, text)
	_ = handle
	return err
}

func (c *OpenAI) Cancel(_ context.Context, handle string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch := c.inbox[handle]; ch != nil {
		close(ch)
		delete(c.inbox, handle)
	}
	return nil
}

func (c *OpenAI) chanFor(id string) chan string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inbox == nil {
		c.inbox = map[string]chan string{}
	}
	if c.inbox[id] == nil {
		c.inbox[id] = make(chan string, 4)
	}
	return c.inbox[id]
}

func (c *OpenAI) scan(b []byte) error {
	if c.DLP != nil {
		return c.DLP(b)
	}
	return nil
}

func (c *OpenAI) model() string {
	if c.Model != "" {
		return c.Model
	}
	return "gpt-4o-mini"
}
