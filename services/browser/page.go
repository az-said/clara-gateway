package browser

import (
	"context"
	"encoding/json"
)

// Page is the real (merchant) page. Tests can stub it.
type Page interface {
	Navigate(ctx context.Context, url string) error
	URL() string
	Title() string
	InnerText(ctx context.Context) (string, error)
	HTML(ctx context.Context) (string, error)
	ClickXY(ctx context.Context, x, y int) error
	ClickSelector(ctx context.Context, sel string) error
	Fill(ctx context.Context, sel, text string) error
	Type(ctx context.Context, text string) error
	Press(ctx context.Context, key string) error
	Scroll(ctx context.Context, dy int) error
	Select(ctx context.Context, sel string, values []string) error
	SetFiles(ctx context.Context, sel string, paths []string) error
	InfoAt(ctx context.Context, x, y int) (*ElemInfo, error)
	Focused(ctx context.Context) (*ElemInfo, error)
	Dump(ctx context.Context) (*Dump, error)
	Eval(ctx context.Context, js string, args ...any) (string, error)
	SetViewport(w, h int)
	SetExtraHeaders(h map[string]string)
	Close()
}

// Projector is the masked-DOM renderer (ADR 0023).
type Projector interface {
	SetHTML(ctx context.Context, html string) error
	Screenshot(ctx context.Context, w, h int) ([]byte, error)
	Close()
}

// ElemInfo is the focused/hit-tested element.
type ElemInfo struct {
	Selector string
	ID       string
	Name     string
	Type     string // input type
	Tag      string
	Label    string
	Value    string
	Href     string
	Box      Rect
}

type Rect struct{ X, Y, W, H int }

type Dump struct {
	URL     string
	Title   string
	Text    string
	HTML    string
	Canvas  bool
	HasCard bool
	Login   bool
	Nodes   []DumpNode
}

type DumpNode struct {
	Ref      string
	Role     string
	Name     string
	Value    string
	Selector string
	Box      Rect
}

func (d *Dump) JSON() []byte {
	b, _ := json.Marshal(d)
	return b
}
