# ADR 0011: Region is first-class from day one; launch is US-only; no HIPAA at launch but nothing precludes it

- Status: Accepted (fixed by spec §4.2, §10, §13)
- Date: 2026-10-12

## Context

Design partners are US mid-market, but enterprise buyers ask about residency in the first call, and retrofitting a region column is the kind of migration that stalls a Series A.

## Decision

`clara.common.v1.Region` is carried on tenant, employee, task, vault record, file, browser session and audit partition. Launch value is `REGION_US` only. Every service rejects a request whose region does not match its own deployment region. Nothing may assume a single region (no global tables keyed without region, no cross-region caches). HIPAA-specific controls are not built, and no decision here would prevent adding them (e.g. per-tenant key hierarchies already exist for crypto-shred).

## Consequences

- Protobuf messages created in Phase 1 already carry `region`. The enum now has `REGION_US` (launch) and `REGION_EU` (declared so mismatch is enforceable; not a launch region).
- Every write path that creates task keys or personas calls `internal/region.Check` against `CLARA_REGION` (ADR 0038).
- Deploy charts are parameterised by `values.region` from the start.
