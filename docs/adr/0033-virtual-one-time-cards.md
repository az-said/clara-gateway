# ADR 0033: Virtual one-time cards issue at the same substitution point as the employee card

- Status: Accepted
- Date: 2026-10-13

## Context

ADR 0006 substitutes the employee's real card at pay. Phase 7 adds virtual one-time cards with a budget cap. Card-masking products (Privacy.com, Stripe Issuing) are not the pitch; Clara still needs a merchant-facing instrument that is not the persona fakecard (I6).

## Decision

- `internal/cards` issues a task-scoped Luhn PAN (fiction IIN `400050`) into `vaultmem` as a virtual card. Production replaces `Issue` with a real issuer behind the same function.
- `GetCardForSubmit(employee, task)` prefers the virtual card; otherwise the stored employee card. `clara-browser.substituteCard` is unchanged except for that lookup.
- Virtual cards are shredded with the task (I4). They never go to the router or the projection.
- Opt-in: callers `Issue` explicitly. Clara/skyfare e2e still uses the seeded employee card unless a test issues a virtual one.

## Consequences

- PCI scope stays vault + browser. A live issuer (Stripe Issuing / similar) is a TODO, not a CI path.
