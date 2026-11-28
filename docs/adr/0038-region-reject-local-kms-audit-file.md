# ADR 0038: Region mismatch reject, local KMS wrap, gateway rate limit, audit JSONL

- Status: Accepted
- Date: 2026-10-18
- Implements: [ADR 0011](0011-region-first-class.md), [ADR 0012](0012-infrastructure-and-crypto-shred.md)

## Context

Phases 1–7 carried `Region` on records but the enum had only `REGION_US`, keys sat in process memory unwrapped, gateway chat had no intake cap, and the audit chain lived only in RAM. Those were the remaining engineering items that do not need founder keys.

## Decision

- **`REGION_EU` is declared** so mismatch is a real check, not a comment. Launch is still US-only: a process with `CLARA_REGION=us` (default) rejects EU tenants; `CLARA_REGION=eu` rejects US. Unspecified on an explicit request is treated as US. Intake defaults (router / gateway / browser worker) stamp `region.Deploy()` so an EU process does not mint US records that then fail the check.
- **Local envelope wrap** (`internal/kms`): AES-256-GCM master from `CLARA_KMS_MASTER_KEY` (64 hex chars). Empty env → process-ephemeral master (Clara, tests). Vault stores wrapped persona/task keys; the hot cache is still memory-only and shredded with the sealed blobs (I4). Production replaces this package with a KMS/HSM wrap; the vault call sites stay.
- **Gateway intake cap**: 120 requests per employee per minute on `POST /v1/chat` and Connect `CreateTask` (`CLARA_CHAT_RATE` overrides). Excess is HTTP 429 / Connect `ResourceExhausted`.
- **Audit JSONL**: when `CLARA_AUDIT_PATH` is set, each hash-chained entry is appended as one JSON line (mode 0600). In-memory chain remains the source of truth for `Verify` / `Export`.

## Consequences

- Helm `values.region`, optional `kms.masterKeySecret`, and `audit.path` wire the env vars. The master key never lives in git.
- Clara demo without those env vars behaves as before (ephemeral KMS, RAM audit, 120/min).
