// Package instinct is the closed-agent messaging driver (ADR 0009, 0028, 0030).
package instinct

import (
	"context"
	"fmt"
	"strings"

	"github.com/az-said/clara-gateway/services/gateway/channels/imessage"
)

// Deliver sends a masked prompt over IMessageBridge.
func Deliver(ctx context.Context, b imessage.Bridge, to imessage.Identity, maskedPrompt string) error {
	if b == nil {
		return fmt.Errorf("no imessage bridge")
	}
	if strings.TrimSpace(maskedPrompt) == "" {
		return fmt.Errorf("empty prompt")
	}
	_, err := b.Send(ctx, to, imessage.OutboundMessage{Text: maskedPrompt})
	return err
}
