# ADR 0005: Mask PII only; quasi-identifiers are out of scope; `privacy_level` enum reserved

- Status: Accepted (fixed by spec §3, §13)
- Date: 2026-10-12

## Context

A flight NYC→LON on given dates, or an employer name typed into a corporate-fare field, identifies a person statistically but is inherent to the task. Masking them would break the task or require simulating the merchant.

## Decision

Mask PII (`clara.common.v1.PiiType`) only. Quasi-identifiers (itineraries, dates, employer names, loyalty-program affiliations) are not masked and this is documented to users (`docs/threat-model.md`, "Out of scope"). No "strict mode" is built now. `clara.common.v1.PrivacyLevel` exists with a single value `PRIVACY_LEVEL_PII_ONLY` and is carried on tasks and tenants so a stricter level can be added without a migration.

## Consequences

- The `skyfare` fixture deliberately has an `employer` field that stays unmasked; tests must not treat it as a leak.
- Masking-quality metrics (§9.2) are computed over PII types only.
