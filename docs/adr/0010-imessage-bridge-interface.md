# ADR 0010: iMessage via a bridge (BlueBubbles or Sendblue) behind one `IMessageBridge` interface

- Status: Accepted (spec §4.1, §13); PoC implementation chosen in ADR 0028 (BlueBubbles)
- Date: 2026-10-12

## Context

There is no iMessage API. Two viable bridges exist: BlueBubbles (self-hosted on a Mac signed into an Apple ID; messages originate from the real number; one Mac per identity) and Sendblue (hosted; provisions numbers; scalable; per-number cost). Both are needed at different stages (PoC vs production) and iMessage is both an employee channel and the Instinct transport.

## Decision

`services/gateway/channels/imessage` defines:

```go
type IMessageBridge interface {
    Send(ctx, to Identity, msg OutboundMessage) (MessageID, error)   // text + attachments
    Events(ctx) (<-chan InboundEvent, error)                           // messages, delivery, read, typing
    Identity() Identity                                                // the number/Apple ID this bridge sends as
}
```

with `bluebubbles` and `sendblue` implementations selected by config. Nothing above the interface knows which one is in use.

## Consequences

- The Instinct driver (ADR 0009) depends only on `IMessageBridge`.
- Channel identities are signed and bound to enrolled employees in the gateway; the bridge is never trusted to assert who the employee is beyond the number it reports.
