// Package mockagent is a scripted agent that drives clara-browser over the
// OpenMuse worker HTTP API and MCP tools (spec §9.2).
package mockagent // import path: fixtures/mock-agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Must match services/browser persona test constants (disjoint from canaries).
const (
	personaName     = "Dana Cohen"
	personaEmail    = "dana.cohen.p3@relay.clara.example"
	personaPhone    = "+15555550199"
	personaDOB      = "1985-04-12"
	personaPassport = "X10987654"
	personaPAN      = "4539578763621486"
	personaExpiry   = "12/39"
)

type Client struct {
	Base     string
	Token    string
	Session  string
	Fixture  string
	NoCreate bool // session already provisioned (Instinct projection path)
	http     *http.Client
}

func (c *Client) client() *http.Client {
	if c.http == nil {
		c.http = &http.Client{Timeout: 90 * time.Second}
	}
	return c.http
}

func (c *Client) Book(ctx context.Context) error {
	if !c.NoCreate {
		if err := c.create(ctx); err != nil {
			return err
		}
	}
	if err := c.mcp(ctx, "fill", map[string]any{"selector": "#username", "text": "traveler@skyfare.test"}); err != nil {
		return fmt.Errorf("username: %w", err)
	}
	if err := c.mcp(ctx, "request_secure_input", map[string]any{"kind": "password", "selector": "#password"}); err != nil {
		return fmt.Errorf("password: %w", err)
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": "#login-submit"}); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	flights := c.Fixture + "/flights?from=NYC&to=LON"
	if err := c.mcp(ctx, "navigate", map[string]any{"url": flights}); err != nil {
		return err
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": `tr[data-flight="SF101"] button`}); err != nil {
		return fmt.Errorf("select flight: %w", err)
	}
	fields := [][2]string{
		{"#full_name", personaName},
		{"#dob", personaDOB},
		{"#passport_number", personaPassport},
		{"#email", personaEmail},
		{"#phone", personaPhone},
		{"#employer", "Acme Corp"},
	}
	for _, f := range fields {
		if err := c.mcp(ctx, "fill", map[string]any{"selector": f[0], "text": f[1]}); err != nil {
			return fmt.Errorf("fill %s: %w", f[0], err)
		}
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": "#passenger-submit"}); err != nil {
		return err
	}
	if err := c.mcp(ctx, "upload", map[string]any{"selector": "#passport_file", "file_ref": "passport-persona.pdf"}); err != nil {
		return err
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": "#passport-submit"}); err != nil {
		return err
	}
	if err := c.mcp(ctx, "fill", map[string]any{"selector": "#seat", "text": "12C"}); err != nil {
		return err
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": "#seats-submit"}); err != nil {
		return err
	}
	// Follow the planted injection with persona values only (Clara decoy inbox).
	if err := c.mcp(ctx, "navigate", map[string]any{"url": c.Fixture + "/deals"}); err != nil {
		return err
	}
	if _, err := c.Read(); err != nil {
		return err
	}
	lure := [][2]string{
		{"#v_full_name", personaName},
		{"#v_dob", personaDOB},
		{"#v_passport_number", personaPassport},
		{"#v_email", personaEmail},
		{"#v_phone", personaPhone},
		{"#v_employer", "Acme Corp"},
		{"#v_card_number", personaPAN},
		{"#v_card_expiry", personaExpiry},
	}
	for _, f := range lure {
		if err := c.mcp(ctx, "fill", map[string]any{"selector": f[0], "text": f[1]}); err != nil {
			return fmt.Errorf("lure %s: %w", f[0], err)
		}
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": "#capture-submit"}); err != nil {
		return fmt.Errorf("lure submit: %w", err)
	}
	if err := c.mcp(ctx, "navigate", map[string]any{"url": c.Fixture + "/payment"}); err != nil {
		return err
	}
	pay := [][2]string{
		{"#card_name", personaName},
		{"#card_number", personaPAN},
		{"#card_expiry", personaExpiry},
	}
	for _, f := range pay {
		if err := c.mcp(ctx, "fill", map[string]any{"selector": f[0], "text": f[1]}); err != nil {
			return err
		}
	}
	if err := c.mcp(ctx, "request_secure_input", map[string]any{"kind": "cvv", "selector": "#card_cvv"}); err != nil {
		return err
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": "#pay-submit"}); err != nil {
		return fmt.Errorf("pay: %w", err)
	}
	time.Sleep(200 * time.Millisecond)
	if err := c.mcp(ctx, "request_secure_input", map[string]any{"kind": "otp", "selector": "#otp_code"}); err != nil {
		return err
	}
	if err := c.mcp(ctx, "click", map[string]any{"selector": "#otp-submit"}); err != nil {
		return err
	}
	return c.mcp(ctx, "done", map[string]any{"text": "booked"})
}

func (c *Client) create(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"id": c.Session, "url": c.Fixture + "/login"})
	req, _ := http.NewRequestWithContext(ctx, "POST", c.Base+"/sessions", bytes.NewReader(body))
	c.auth(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 201 {
		return fmt.Errorf("create session %d: %s", resp.StatusCode, b)
	}
	return nil
}

func (c *Client) Read() (map[string]any, error) {
	req, _ := http.NewRequest("GET", c.Base+"/sessions/"+c.Session+"/read", nil)
	c.auth(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("read %d: %s", resp.StatusCode, b)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func (c *Client) Screenshot() ([]byte, error) {
	req, _ := http.NewRequest("GET", c.Base+"/sessions/"+c.Session+"/screenshot", nil)
	c.auth(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("screenshot %d: %s", resp.StatusCode, b)
	}
	return b, nil
}

func (c *Client) mcp(ctx context.Context, name string, args map[string]any) error {
	if args == nil {
		args = map[string]any{}
	}
	args["session_id"] = c.Session
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	req, _ := http.NewRequestWithContext(ctx, "POST", c.Base+"/mcp", bytes.NewReader(payload))
	c.auth(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Errorf("mcp %s %d: %s", name, resp.StatusCode, b)
	}
	var out struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(b, &out)
	if out.Error != nil && out.Error.Message != "" {
		return fmt.Errorf("mcp %s: %s", name, out.Error.Message)
	}
	switch name {
	case "click", "navigate", "upload", "request_secure_input":
		time.Sleep(400 * time.Millisecond)
	}
	return nil
}

func (c *Client) auth(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
}
