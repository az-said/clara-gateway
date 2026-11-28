# ADR 0035: Jev is an HTTP confirm/deny client, off by default, fail closed

- Status: Accepted
- Date: 2026-10-13

## Context

ADR 0007 defined Jev as a `SecondOpinion` trait with no client in Phase 2. Phase 7 must wire the opt-in path. Candidate spans go to TypeSafe when a tenant enables it; that is disclosed.

## Decision

- `engines/mask/src/detect/jev.rs` (`grpc` feature) POSTs `{text, span, proposed_type}` and reads `{p}`. Missing or zero `p` denies the candidate. No offsets, so Jev never finds spans.
- Enabled only when `CLARA_JEV_URL` is set *and* the classify request has `jev_enabled`. If the tenant asks for Jev and no client is configured, classify fails closed (`JevUnavailable`).
- WASM / `--no-default-features` does not compile the HTTP client.

## Consequences

- Document for tenants: enabling Jev sends candidate *text* to TypeSafe (`docs/soc2/controls.md`). CI never calls a real TypeSafe endpoint.
