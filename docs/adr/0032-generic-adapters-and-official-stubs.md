# ADR 0032: Generic AG-UI / A2A / OpenAI-compatible adapters; official APIs fail closed until published

- Status: Accepted
- Date: 2026-10-13

## Context

Phase 7 requires generic adapters and a place to swap in official Dots/Muse/Instinct APIs. Those official APIs do not exist yet. Inventing a fake vendor protocol would be product scope.

## Decision

- `services/router/provider.go` records the §8 `AgentProvider` interface.
- `drivers/generic` implements OpenAI chat-completions, AG-UI SSE, and A2A JSON-RPC `message/send`. Every request body passes `vault.ScanOutbound` before the HTTP call (I1).
- `drivers/official` returns `ErrNotPublished` for `dots` and `muse`. ListProviders shows them `enabled=false`. Instinct stays on the consumer-account messaging driver (ADR 0009) until an official API appears; then this package is the swap point.
- CI uses httptest fakes. No live vendor keys in the repo.

## Consequences

- Slash prefixes `/openai`, `/agui`, `/a2a` work when the corresponding URL is configured on the router. `/dots` and `/muse` fail with a clear error.
