package generic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AGUI is a CopilotKit AG-UI-compatible SSE adapter (Phase 7).
type AGUI struct {
	Base string
	HTTP *http.Client
	DLP  func([]byte) error
}

func (c *AGUI) Slug() string { return "agui" }

func (c *AGUI) Run(ctx context.Context, maskedPrompt string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"threadId": "clara",
		"messages": []map[string]string{{"role": "user", "content": maskedPrompt}},
	})
	if c.DLP != nil {
		if err := c.DLP(body); err != nil {
			return "", err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+"/agent", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("agui %d: %s", resp.StatusCode, raw)
	}
	return readAGUIFinal(resp.Body)
}

func readAGUIFinal(r io.Reader) (string, error) {
	sc := bufio.NewScanner(r)
	var last string
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var ev struct {
			Type    string `json:"type"`
			Delta   string `json:"delta"`
			Content string `json:"content"`
			Result  string `json:"result"`
		}
		if json.Unmarshal([]byte(raw), &ev) != nil {
			last = raw
			continue
		}
		switch {
		case ev.Content != "":
			last = ev.Content
		case ev.Delta != "":
			last += ev.Delta
		case ev.Result != "":
			last = ev.Result
		case ev.Type == "RUN_FINISHED" || ev.Type == "TEXT_MESSAGE_END":
			return last, nil
		}
	}
	if last == "" {
		return "", fmt.Errorf("agui: empty stream")
	}
	return last, sc.Err()
}
