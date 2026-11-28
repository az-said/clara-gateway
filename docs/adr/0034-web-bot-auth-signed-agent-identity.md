# ADR 0034: Merchant-facing identity is HTTP Message Signatures plus a local TAP/Agent Pay assertion

- Status: Accepted; assertion superseded by ADR 0039
- Date: 2026-10-13

## Context

I6 and the founding brief require a signed, whitelistable agent identity toward merchants (Web Bot Auth, Visa TAP, Mastercard Agent Pay). Clara is not a Visa/Mastercard principal. Inventing network participation would be false.

## Decision

- `internal/agentauth` signs an RFC 9421 subset (`Signature-Input`, `Signature`, `Signature-Agent`) with Ed25519 and a `Clara-Agent-Assertion` (`keyid.payload.sig`) over `host|created|keyid` — never PII.
- `clara-browser` attaches those headers on Navigate via Chromium extra HTTP headers (and the fake page in tests).
- Visa TAP and Mastercard Agent Pay are the same assertion interface; when those calling conventions exist, replace `Assertion` without changing the substitution or header attach point.
- `Signature-Agent` is `CLARA_SECURE_ORIGIN` (default `https://secure.clara.example`) until Q4 (ADR 0037).

## Consequences

- Skyfare records hits so merchant-visible identity can be asserted in tests. Merchants that do not verify signatures still receive real employee values at submit (I6).
