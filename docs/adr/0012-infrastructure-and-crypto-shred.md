# ADR 0012: Kubernetes with sandboxed browser pods; Postgres/Redis/NATS/S3; KMS envelope encryption and crypto-shred

- Status: Accepted (fixed by spec §4.2, §3, §10)
- Date: 2026-10-12

## Context

Browser pods run untrusted web content on behalf of untrusted agents; mapping tables are the crown jewels; GDPR/CCPA deletion must be cheap; PCI scope must be small.

## Decision

- **Kubernetes.** Browser pods on a dedicated node pool under gVisor (`runsc`) or Kata; warm pool sized by queue depth; one browser context per task; ephemeral.
- **Postgres** (tasks, users, providers, audit index), **Redis** (session routing, short-lived caches), **NATS JetStream** (per-session action/event streams, approvals, outbox), **S3-compatible** object store with SSE and per-object data keys (files, receipts, opt-in recordings).
- **KMS/HSM** wraps per-employee persona keys and per-task data keys. Vault records are envelope-encrypted; the hot cache is memory-only. **Crypto-shred** = delete the key: task keys at teardown (invariant I4, verified by attempting a read), employee keys at offboarding / DSAR.
- **mTLS + SPIFFE** identities between services; `clara-vault` authorises `GetCredential`/`GetCard` by caller identity (`clara-browser` only), which is what keeps PAN out of `router`, `gateway`, logs and the projection (PCI scope limited to `vault` + `browser` + `mask`).
- **OpenTelemetry** everywhere; all logs pass through `clara-mask` redaction before any sink.

## Consequences

- `deploy/` holds Helm charts, the gVisor node pool and KMS wiring (Phase 4+).
- Audit log is append-only and hash-chained (`clara.policy.v1.AuditEntry`); exportable for SOC 2; visible in the console.
