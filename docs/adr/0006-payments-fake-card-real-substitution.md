# ADR 0006: Luhn-valid decoy card in the persona; real card substituted at submit in the real browser

- Status: Accepted for now (spec §6.2, §13); virtual one-time cards and verified-agent rails are Phase 7
- Date: 2026-10-12

## Context

Agents need a card to complete a checkout UI; the merchant needs a real one. Card masking as a product is commoditised (Stripe Link, Privacy.com, Ramp) and the brief rejects it as the pitch, but the persona still needs a card limb.

## Decision

- `engines/mask::fakecard` generates a Luhn-valid PAN with a realistic brand BIN prefix, matching expiry, CVV and the persona's cardholder name. The persona carries exactly one such card.
- Fake PANs are checked against known test-BIN lists (so detectors do not treat them as test data) and issued-BIN collision lists (so they can never coincide with a live card).
- `clara-browser` substitutes the real card from `clara-vault` at submit time. The real PAN never leaves the `vault`/`browser`/`mask` boundary (PCI scope, spec §10); `clara-router` and `clara-gateway` only ever see last4 in approval details and keyed digests for DLP (ADR 0015).
- Later: Visa Trusted Agent Protocol / Mastercard Agent Pay / virtual one-time cards, behind the same substitution point. Phase 7 landed the substitution lookup and a mem issuer (ADR 0033) plus signed merchant identity (ADR 0034).

## Consequences

- The CI canary PANs use the unissued `999` prefix for the opposite reason: they must never collide with a live card either, while still being Luhn-valid so the deterministic detector fires on them.
- `PAYMENT` actions always require a policy decision (invariant I3); the approval card shows real last4, amount and merchant, never the full PAN.
