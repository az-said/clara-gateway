package router

import (
	"context"

	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
)

// Caps is AgentProvider.Capabilities (spec §8).
type Caps = routerv1.ProviderCapabilities

// Event is a normalized adapter event. Text is still in surrogates.
type Event struct {
	Kind string // progress | question | final | error
	Text string
}

// Provider is the §8 adapter interface. Every outbound byte must pass
// the caller's DLP tap before it leaves the process.
type Provider interface {
	Slug() string
	Capabilities() *Caps
	Start(ctx context.Context, maskedPrompt string) (string, error)
	Events(ctx context.Context, handle string) (<-chan Event, error)
	Send(ctx context.Context, handle, text string) error
	Cancel(ctx context.Context, handle string) error
}
