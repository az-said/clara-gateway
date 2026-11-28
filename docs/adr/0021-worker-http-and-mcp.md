# ADR 0021: OpenMuse worker HTTP is the agent-facing shim; MCP is a second translator onto the same service

- Status: Accepted
- Date: 2026-10-13

## Context

Phase 3 must speak the CopilotKit OpenMuse Playwright-worker HTTP API (ADR 0013) and the MCP/CUA tool set in spec §7.1. Masking must not be reimplemented in either surface.

## Decision

- `services/browser` implements `clara.browser.v1.BrowserService`.
- HTTP on `CLARA_BROWSER_LISTEN` (default `127.0.0.1:8790`) is the OpenMuse worker contract: `Authorization: Bearer $WORKER_TOKEN` (min 32 chars), `{error:{code,message}}`, session UUID, 1280×800 PNG, read cap 100_000 chars, PDF downloads ≤10 MiB.
- MCP JSON-RPC (`POST /mcp`) exposes `navigate`, `snapshot`, `screenshot`, `click`, `type`, `fill`, `press`, `scroll`, `select`, `upload`, `download`, `request_secure_input`, `done` as calls into the same service. The mock agent drives MCP for scripted bookings (stable refs); worker HTTP is covered for OpenMuse compatibility and I1 capture of `read`/`screenshot`.
- gRPC `BrowserService` listens on `CLARA_BROWSER_GRPC` (default `127.0.0.1:50052`) for `clara-router` later.

## Consequences

- OpenMuse is pointed at this process via `BROWSER_WORKER_URL` + `WORKER_TOKEN` with no agent changes.
- Web projection (`GET /s/<sid>?t=`) landed in Phase 6 (ADR 0029); `StreamMaskedDom` and the SSE viewer share the same masked frame publisher.
