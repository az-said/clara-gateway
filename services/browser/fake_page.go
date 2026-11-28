package browser

import (
	"context"
	"net/url"
	"strings"
	"sync"
)

// fakePage is an in-memory page for tests that must not launch Chromium
// (I2, hold queue, allowlist, worker auth).
type fakePage struct {
	mu        sync.Mutex
	url       string
	title     string
	text      string
	html      string
	fills     map[string]string
	clicks    int
	seqClicks int
	viewport  struct{ w, h int }
	nodes     []DumpNode
	headers   map[string]string
}

func newFakePage(start string) *fakePage {
	p := &fakePage{url: start, title: "fake", fills: map[string]string{}, html: "<html><body>fake</body></html>", text: "fake"}
	p.nodes = []DumpNode{
		{Ref: "go", Role: "button", Name: "Go", Selector: "#go", Box: Rect{X: 10, Y: 10, W: 40, H: 20}},
		{Ref: "pay", Role: "button", Name: "Pay $612", Selector: "#pay-submit", Box: Rect{X: 10, Y: 40, W: 80, H: 20}},
	}
	return p
}

func (p *fakePage) Navigate(_ context.Context, raw string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.url = raw
	u, _ := url.Parse(raw)
	p.title = u.Path
	p.text = "navigated " + raw
	p.html = "<html><body>" + p.text + "</body></html>"
	return nil
}
func (p *fakePage) URL() string   { p.mu.Lock(); defer p.mu.Unlock(); return p.url }
func (p *fakePage) Title() string { p.mu.Lock(); defer p.mu.Unlock(); return p.title }
func (p *fakePage) InnerText(context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.text, nil
}
func (p *fakePage) HTML(context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.html, nil
}
func (p *fakePage) ClickXY(_ context.Context, x, y int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clicks++
	p.text = "clicked"
	p.html = "<html><body>clicked</body></html>"
	_ = x
	_ = y
	return nil
}
func (p *fakePage) ClickSelector(_ context.Context, sel string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clicks++
	if strings.Contains(sel, "pay") {
		p.text += " pay-clicked"
	}
	return nil
}
func (p *fakePage) Fill(_ context.Context, sel, text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fills[sel] = text
	return nil
}
func (p *fakePage) Type(_ context.Context, text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fills["_focused"] += text
	return nil
}
func (p *fakePage) Press(context.Context, string) error { return nil }
func (p *fakePage) Scroll(context.Context, int) error   { return nil }
func (p *fakePage) Select(context.Context, string, []string) error {
	return nil
}
func (p *fakePage) SetFiles(context.Context, string, []string) error { return nil }
func (p *fakePage) InfoAt(context.Context, int, int) (*ElemInfo, error) {
	return &ElemInfo{Selector: "#go", Tag: "button", Label: "Go"}, nil
}
func (p *fakePage) Focused(context.Context) (*ElemInfo, error) {
	return &ElemInfo{Selector: "#full_name", Tag: "input", Type: "text", ID: "full_name"}, nil
}
func (p *fakePage) Dump(context.Context) (*Dump, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return &Dump{URL: p.url, Title: p.title, Text: p.text, HTML: p.html, Nodes: p.nodes, HasCard: strings.Contains(p.url, "payment"), Login: strings.Contains(p.url, "login")}, nil
}
func (p *fakePage) Eval(context.Context, string, ...any) (string, error) { return "", nil }
func (p *fakePage) SetViewport(w, h int)                                 { p.viewport.w, p.viewport.h = w, h }
func (p *fakePage) SetExtraHeaders(h map[string]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.headers = h
}
func (p *fakePage) Close() {}

type fakeProj struct {
	html string
	png  []byte
}

func (p *fakeProj) SetHTML(_ context.Context, html string) error { p.html = html; return nil }
func (p *fakeProj) Screenshot(context.Context, int, int) ([]byte, error) {
	// Minimal PNG header so callers treat it as an image.
	png := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	png = append(png, []byte(p.html)...)
	p.png = png
	return png, nil
}
func (p *fakeProj) Close() {}
