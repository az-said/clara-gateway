# ADR 0031: First real-merchant whitelist is a draft `united.com` rule file; no live booking in CI

- Status: Accepted
- Date: 2026-10-13

## Context

Phase 6 asks for Instinct e2e on `skyfare`, then on the first whitelisted real travel site. Inventing a live United integration (scraping, ToS, real PII) is out of scope and forbidden by the prompt's "never" list.

## Decision

- Add `rules/sites/united.com.yaml` as a **draft** whitelist so `clara-mask` loads a second site. Selectors are unverified placeholders.
- `CLARA_MASK_RULES_DIR` still wins at runtime; the compiled fallback now includes both `skyfare.test.yaml` and `united.com.yaml`.
- No live HTTP to united.com in tests, Clara, or CI. A founder session must record the real DOM before selectors are treated as authoritative (TODO).

## Consequences

- Classifier-as-backstop still runs on undeclared United fields (ADR 0007). Wrong placeholders fail safe (over-mask), not under-mask.
- The first paying-design-partner site can replace United by adding another yaml; nothing in the driver is United-specific.
