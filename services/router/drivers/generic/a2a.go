package generic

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

// A2A is a Google A2A JSON-RPC message/send adapter (Phase 7).
type A2A struct {
	Base string
	HTTP *http.Client
	DLP  func([]byte) error
}

func (c *A2A) Slug() string { return "a2a" }

func (c *A2A) Send(ctx context.Context, maskedPrompt string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "message/send",
		"params": map[string]any{
			"message": map[string]any{
				"role":  "user",
				"parts": []map[string]string{{"text": maskedPrompt}},
			},
		},
	})
	if c.DLP != nil {
		if err := c.DLP(body); err != nil {
			return "", err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+"/", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("a2a %d: %s", resp.StatusCode, raw)
	}
	var out struct {
		Result struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
			Message string `json:"message"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", fmt.Errorf("a2a: %s", out.Error.Message)
	}
	if len(out.Result.Parts) > 0 {
		return out.Result.Parts[0].Text, nil
	}
	return out.Result.Message, nil
}
