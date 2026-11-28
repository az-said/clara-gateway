# ADR 0017: CI canary gate — deterministic synthetic identities, variant-expanded byte-level scan, wired before there is traffic

- Status: Accepted (gate required by spec §9.2; design decided here)
- Date: 2026-10-12

## Context

Invariant I1 ("no real value ever appears in any payload to an agent provider, in logs, traces, metrics or the projection stream") needs a test that does not depend on the masking pipeline being right about itself. The prompt forbids real PII anywhere in the repo, so tests need PII-shaped values that are safe by construction.

## Decision

- `internal/canary` generates synthetic identities deterministically from a seed (ChaCha8 seeded from SHA-256 of the seed): names from deliberately uncommon lists, emails under the reserved `.invalid` TLD, phones in the fictional `555-01xx` range, Luhn-valid PANs with the unissued `999` prefix, passport-shaped IDs, DOBs, addresses. `testdata/canaries.json` is committed; `canary verify` fails CI if it drifts from the generator.
- `canary scan` expands each canary into the renderings clara-mask must also catch (ticket-style `LAST/FIRST`, `F. Last`, dotted/underscored handles, US/EU/long/ticket date forms, phone groupings, PAN groupings, URL-encoding) and scans every file byte-level in three modes: case-insensitive raw, whitespace-collapsed (line breaks, NBSP, zero-width chars, soft hyphens), and digit-only projection. Binary files (PNG, PDF) are scanned as bytes.
- CI runs the scan over `artifacts/agent-egress/` (where every e2e run writes everything that was sent toward an agent: prompts, DOM frames, screenshots, downloads, capture-endpoint logs) and over the repository itself (docs, fixtures, services), excluding only the canary file. Any hit fails the build. The gate is wired in Phase 1 so that the first byte of agent traffic in Phase 3 is already covered.
- Tests seed the `skyfare` traveler from a canary identity so the fixture's own `/capture` log is scannable the same way.

## Consequences

- Canary names/surnames must stay uncommon; adding a common surname would create false positives in prose. Family name alone is a variant on purpose.
- The expansion list is the CI-side spec for clara-mask's variant sets (ADR 0004); when Phase 2 adds a variant to the Rust engine, it is added here too and a golden test pins both.
- Screenshots in CI artifacts are allowed only when they are masked renders; the gate OCRs nothing — OCR canary checks are a separate Phase 3 test.
