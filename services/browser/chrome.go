package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const defaultViewW, defaultViewH = 1280, 800

type chromePair struct {
	browser *rod.Browser
	stop    func()
	real    *rodPage
	proj    *rodProj
}

type rodPage struct {
	p      *rod.Page
	viewW  int
	viewH  int
	closed bool
}

type rodProj struct {
	p *rod.Page
}

// ChromeAvailable reports whether a Chromium binary can be launched.
func ChromeAvailable() bool {
	_, ok := chromeAvailable()
	return ok
}

func chromeAvailable() (string, bool) {
	if b := os.Getenv("CLARA_CHROME"); b != "" {
		if _, err := os.Stat(b); err == nil {
			return b, true
		}
	}
	if p, exists := launcher.LookPath(); exists {
		return p, true
	}
	return "", false
}

func launchChrome(ctx context.Context, headless bool) (*chromePair, error) {
	bin, ok := chromeAvailable()
	if !ok {
		return nil, fmt.Errorf("BROWSER_UNAVAILABLE: no Chrome/Chromium on PATH")
	}
	l := launcher.New().Bin(bin).Leakless(false).NoSandbox(true).Headless(headless)
	l = l.Set("disable-dev-shm-usage").Set("disable-gpu")
	u, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("BROWSER_UNAVAILABLE: %w", err)
	}
	b := rod.New().ControlURL(u)
	if err := b.Connect(); err != nil {
		l.Kill()
		return nil, fmt.Errorf("BROWSER_UNAVAILABLE: %w", err)
	}
	realP, err := b.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		b.Close()
		l.Kill()
		return nil, err
	}
	projP, err := b.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		b.Close()
		l.Kill()
		return nil, err
	}
	pair := &chromePair{
		browser: b,
		stop: func() {
			_ = b.Close()
			l.Kill()
		},
		real: &rodPage{p: realP, viewW: defaultViewW, viewH: defaultViewH},
		proj: &rodProj{p: projP},
	}
	_ = pair.real.setViewport(defaultViewW, defaultViewH)
	_ = pair.proj.setViewport(defaultViewW, defaultViewH)
	return pair, nil
}

func (p *rodPage) setViewport(w, h int) error {
	p.viewW, p.viewH = w, h
	return p.p.SetViewport(&proto.EmulationSetDeviceMetricsOverride{Width: w, Height: h, DeviceScaleFactor: 1})
}

func (p *rodProj) setViewport(w, h int) error {
	return p.p.SetViewport(&proto.EmulationSetDeviceMetricsOverride{Width: w, Height: h, DeviceScaleFactor: 1})
}

func (p *rodPage) SetViewport(w, h int) { _ = p.setViewport(w, h) }

func (p *rodPage) SetExtraHeaders(h map[string]string) {
	if p == nil || p.p == nil || h == nil {
		return
	}
	kv := make([]string, 0, len(h)*2)
	for k, v := range h {
		kv = append(kv, k, v)
	}
	_, _ = p.p.SetExtraHeaders(kv)
}

func (p *rodPage) Navigate(ctx context.Context, raw string) error {
	nctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	page := p.p.Context(nctx)
	if err := page.Navigate(raw); err != nil {
		return fmt.Errorf("NAVIGATION_FAILED: %w", err)
	}
	select {
	case <-nctx.Done():
		return nctx.Err()
	case <-time.After(250 * time.Millisecond):
		return nil
	}
}

func (p *rodPage) URL() string {
	info, err := p.p.Info()
	if err != nil || info == nil {
		return ""
	}
	return info.URL
}

func (p *rodPage) Title() string {
	info, err := p.p.Info()
	if err != nil || info == nil {
		return ""
	}
	return info.Title
}

func (p *rodPage) InnerText(ctx context.Context) (string, error) {
	nctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, err := p.p.Context(nctx).Eval(`() => document.body ? (document.body.innerText || "") : ""`)
	if err != nil {
		return "", err
	}
	return v.Value.Str(), nil
}

func (p *rodPage) HTML(ctx context.Context) (string, error) {
	nctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, err := p.p.Context(nctx).Eval(`() => document.documentElement ? document.documentElement.outerHTML : ""`)
	if err != nil {
		return "", err
	}
	return v.Value.Str(), nil
}

func (p *rodPage) ClickXY(ctx context.Context, x, y int) error {
	page := p.p.Context(ctx)
	if err := page.Mouse.MoveTo(proto.Point{X: float64(x), Y: float64(y)}); err != nil {
		return err
	}
	return page.Mouse.Click(proto.InputMouseButtonLeft, 1)
}

func (p *rodPage) ClickSelector(ctx context.Context, sel string) error {
	nctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := p.p.Context(nctx).Eval(`(sel) => {
      const el = document.querySelector(sel);
      if (!el) throw new Error("missing " + sel);
      if (el.form && (el.tagName === "BUTTON" || el.type === "submit")) {
        if (el.form.requestSubmit) el.form.requestSubmit(el);
        else el.form.submit();
        return true;
      }
      el.click();
      return true;
    }`, sel)
	return err
}

func (p *rodPage) Fill(ctx context.Context, sel, text string) error {
	nctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err := p.p.Context(nctx).Eval(`(sel, text) => {
      const el = document.querySelector(sel);
      if (!el) throw new Error("missing " + sel);
      el.focus();
      el.value = text;
      el.dispatchEvent(new Event("input", {bubbles: true}));
      el.dispatchEvent(new Event("change", {bubbles: true}));
      return true;
    }`, sel, text)
	return err
}

func (p *rodPage) Type(ctx context.Context, text string) error {
	return p.p.Context(ctx).InsertText(text)
}

func (p *rodPage) Press(ctx context.Context, key string) error {
	k := mapKey(key)
	if k == 0 {
		return fmt.Errorf("unsupported key %q", key)
	}
	return p.p.Context(ctx).Keyboard.Press(k)
}

func (p *rodPage) Scroll(ctx context.Context, dy int) error {
	_, err := p.p.Context(ctx).Eval(`(dy) => window.scrollBy(0, dy)`, dy)
	return err
}

func (p *rodPage) Select(ctx context.Context, sel string, values []string) error {
	nctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	el, err := p.p.Context(nctx).Timeout(5 * time.Second).Element(sel)
	if err != nil {
		return err
	}
	return el.Select(values, true, rod.SelectorTypeText)
}

func (p *rodPage) SetFiles(ctx context.Context, sel string, paths []string) error {
	nctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	page := p.p.Context(nctx).Timeout(5 * time.Second)
	el, err := page.Element(sel)
	if err != nil {
		return err
	}
	return el.SetFiles(paths)
}

func (p *rodPage) InfoAt(ctx context.Context, x, y int) (*ElemInfo, error) {
	v, err := p.p.Context(ctx).Eval(`(x, y) => {
      const el = document.elementFromPoint(x, y);
      if (!el) return "";
      const r = el.getBoundingClientRect();
      const id = el.id ? ('#' + el.id) : '';
      const name = el.getAttribute('name') || '';
      const label = (el.labels && el.labels[0] && el.labels[0].innerText) || el.getAttribute('aria-label') || el.innerText || '';
      return JSON.stringify({
        selector: id || (name ? ('[name="' + name + '"]') : el.tagName.toLowerCase()),
        id: el.id || '', name, type: (el.type || '').toLowerCase(),
        tag: el.tagName.toLowerCase(), label: (label || '').slice(0, 200),
        value: el.value || '', href: el.href || '',
        box: {X: Math.round(r.x), Y: Math.round(r.y), W: Math.round(r.width), H: Math.round(r.height)}
      });
    }`, x, y)
	if err != nil {
		return nil, err
	}
	return parseElem(v.Value.Str())
}

func (p *rodPage) Focused(ctx context.Context) (*ElemInfo, error) {
	v, err := p.p.Context(ctx).Eval(`() => {
      const el = document.activeElement;
      if (!el) return null;
      const r = el.getBoundingClientRect();
      const id = el.id ? ('#' + el.id) : '';
      const name = el.getAttribute('name') || '';
      return JSON.stringify({
        selector: id || (name ? ('[name="' + name + '"]') : el.tagName.toLowerCase()),
        id: el.id || '', name, type: (el.type || '').toLowerCase(),
        tag: el.tagName.toLowerCase(),
        label: ((el.labels && el.labels[0] && el.labels[0].innerText) || el.getAttribute('aria-label') || '').slice(0, 200),
        value: el.value || '', href: el.href || '',
        box: {X: Math.round(r.x), Y: Math.round(r.y), W: Math.round(r.width), H: Math.round(r.height)}
      });
    }`)
	if err != nil {
		return nil, err
	}
	return parseElem(v.Value.Str())
}

func (p *rodPage) Dump(ctx context.Context) (*Dump, error) {
	nctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	v, err := p.p.Context(nctx).Eval(`() => {
      const nodes = [];
      const els = document.querySelectorAll('a, button, input, select, textarea, [role], h1, label');
      els.forEach((el, i) => {
        const r = el.getBoundingClientRect();
        const id = el.id || '';
        const name = el.getAttribute('name') || '';
        const ref = id || name || ('e' + i);
        const sel = id ? ('#' + id) : (name ? ('[name="' + name + '"]') : null);
        nodes.push({
          Ref: ref, Role: (el.getAttribute('role') || el.tagName.toLowerCase()),
          Name: ((el.getAttribute('aria-label') || el.innerText || name || '') + '').slice(0, 200),
          Value: el.value || '', Selector: sel || (el.tagName.toLowerCase() + ':nth-of-type(' + (i+1) + ')'),
          Box: {X: Math.round(r.x), Y: Math.round(r.y), W: Math.round(r.width), H: Math.round(r.height)}
        });
      });
      const hasCard = !!document.querySelector('[autocomplete="cc-number"], #card_number, input[name="card_number"]');
      const login = !!document.querySelector('input[type="password"], #login-form');
      return JSON.stringify({
        URL: location.href, Title: document.title,
        Text: document.body ? document.body.innerText : '',
        HTML: document.documentElement.outerHTML,
        Canvas: !!document.querySelector('canvas'),
        HasCard: hasCard, Login: login, Nodes: nodes
      });
    }`)
	if err != nil {
		return nil, err
	}
	var d Dump
	if err := json.Unmarshal([]byte(v.Value.Str()), &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (p *rodPage) Eval(ctx context.Context, js string, args ...any) (string, error) {
	v, err := p.p.Context(ctx).Eval(js, args...)
	if err != nil {
		return "", err
	}
	return v.Value.Str(), nil
}

func (p *rodPage) Close() {
	if p.closed {
		return
	}
	p.closed = true
	_ = p.p.Close()
}

func (p *rodProj) SetHTML(ctx context.Context, html string) error {
	_, err := p.p.Context(ctx).Eval(`(html) => { document.open(); document.write(html); document.close(); }`, html)
	return err
}

func (p *rodProj) Screenshot(ctx context.Context, w, h int) ([]byte, error) {
	_ = p.setViewport(w, h)
	bin, err := p.p.Context(ctx).Screenshot(true, &proto.PageCaptureScreenshot{Format: proto.PageCaptureScreenshotFormatPng})
	return bin, err
}

func (p *rodProj) Close() { _ = p.p.Close() }

func parseElem(s string) (*ElemInfo, error) {
	if s == "" || s == "null" {
		return nil, nil
	}
	var e ElemInfo
	if err := json.Unmarshal([]byte(s), &e); err != nil {
		// rod may already return a JSON object stringified differently
		return &ElemInfo{Selector: s}, nil
	}
	return &e, nil
}

func mapKey(key string) input.Key {
	switch key {
	case "Enter":
		return input.Enter
	case "Tab", "Shift+Tab":
		return input.Tab
	case "Escape":
		return input.Escape
	case "Backspace":
		return input.Backspace
	case "Delete":
		return input.Delete
	case "ArrowUp":
		return input.ArrowUp
	case "ArrowDown":
		return input.ArrowDown
	case "ArrowLeft":
		return input.ArrowLeft
	case "ArrowRight":
		return input.ArrowRight
	case "Home":
		return input.Home
	case "End":
		return input.End
	case "PageUp":
		return input.PageUp
	case "PageDown":
		return input.PageDown
	default:
		return 0
	}
}
