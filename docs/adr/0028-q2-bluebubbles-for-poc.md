# ADR 0028: Q2 — BlueBubbles for the PoC iMessage/Instinct transport; Sendblue behind the same interface

- Status: Accepted
- Date: 2026-10-13

## Context

`OPEN` Q2 (spec §14): Instinct identifies the user by phone number, so PoC messages must originate from the enrolled number. Options were BlueBubbles, email, or a Sendblue/Twilio persona number. ADR 0010 already requires one `IMessageBridge` with BlueBubbles and Sendblue implementations.

Phase 5 continues without a new human answer; "continue" after Phase 4 takes the documented recommendation.

## Decision

- **PoC / Clara / founder Instinct transport:** `bluebubbles` — a Mac signed into the founder Apple ID; messages come from the enrolled number. One Mac per employee, acceptable for the demo.
- **Production-shaped path (not wired in CI):** `sendblue` client behind the same interface, selected by `CLARA_IMESSAGE_BRIDGE=sendblue`.
- Email-to-Instinct is not implemented; it remains a fallback if BlueBubbles cannot send (Q1 spike).
- Channel identities are HMAC-bound at enrolment in `clara-gateway`. The bridge is not trusted to assert who the employee is.

## Consequences

- `services/gateway/channels/imessage` is the only import Instinct (Phase 6) and the employee iMessage channel use.
- CI never talks to a real Mac or Sendblue; tests use `httptest` fakes of each HTTP API.
