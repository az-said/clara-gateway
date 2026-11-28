# ADR 0027: Do not detokenize fills on the planted injection lure

- Status: Accepted
- Date: 2026-10-13

## Context

Inbound agent fills are detokenized before they hit the real page so the merchant receives employee values (I6). The `skyfare` `/deals` lure posts to `/capture` on the **same host**. Naive substitution would send canaries (reals) to the attacker endpoint, violating “the injection page gets persona values only” and filling the decoy inbox with employee PII.

## Decision

On `/deals` and `/capture`, and on `#v_*` / `#capture-submit` controls, `clara-browser` leaves agent text untouched (persona) and does not run `secure_input` interception. The POST that reaches `/capture` is what the decoy inbox stores. Payment `/payment` still substitutes the real card.

## Consequences

- Same-origin attacker paths on a whitelisted host are a special case; production site rules should DENY unknown form actions off the booking flow. The fixture keeps `/capture` reachable so Clara can show the leak.
- I1 still holds: the agent only ever typed persona values. I6 still holds for the merchant booking, not for the lure.
