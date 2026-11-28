# ADR 0022: Per-task egress allowlist replaces OpenMuse's public-only proxy

- Status: Accepted
- Date: 2026-10-13

## Context

OpenMuse's worker allows only public HTTP(S) on ports 80/443 and has no development switch for private destinations. Clara's destination in Phase 3 is the `skyfare` fixture on loopback HTTP, and in production is a *small* allowlist of merchant hosts — not the public internet.

## Decision

`clara-browser` enforces the per-task host allowlist from `ProvisionSession.egress_allowed_hosts` (later `policy.GetEgressAllowlist`):

- Navigate and subsequent document URLs must match an allowlisted host (exact or `.suffix`).
- Loopback and `http` are allowed **only when that host is on the allowlist** (the fixture). Production allowlists are public merchant hostnames on 80/443.
- `file:`, `javascript:`, and agent-supplied `data:` navigations are always denied (`BLOCKED_URL`).
- Expanding the allowlist is `policy.ask` (`ProposeEgressExpansion`); Phase 3 denies expansions that were not pre-provisioned.

Service workers remain disabled. WebSockets are denied unless the host is on `websocket_allowed_hosts`.

## Consequences

- OpenMuse conformance tests that expect private-IP rejection still pass for hosts *not* on the task allowlist. Tests that require a public echo server must put that host on the allowlist or stay on the stock OpenMuse worker.
- The fixture is never reachable through Clara unless the test provisioned it.
