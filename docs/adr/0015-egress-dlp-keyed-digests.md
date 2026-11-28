# ADR 0015: The egress DLP tap matches keyed digests of normalized variants, so PCI data never leaves the vault boundary

- Status: Accepted (decided here; the tap itself is fixed by spec §2, §8)
- Date: 2026-10-12

## Context

Build prompt §8 requires every byte sent to an agent provider to be checked against the persona's and task's real-value variant sets, and §10 requires that no PAN ever touch `clara-router` or `clara-gateway`. A naive implementation hands the router the real variant strings, including the PAN, to grep for.

## Decision

- `clara-vault` (inside the PCI boundary) asks `clara-mask.ComputeVariantDigests` for `HMAC(digestKey_task, normalize(variant))` over every real variant of every persona and task mapping, and returns a `clara.common.v1.VariantDigestSet` to the router.
- Because `clara-mask` is stateless, `ScanEgressRequest` carries `KeyMaterial` on every call (the same key that produced the digests). `digest_key_id` names the key for audit; it does not look anything up.
- The router's tap (`clara-mask.ScanEgress`, and `internal/dlp` in Go for the hot path) runs the same high-recall candidate proposer over the outbound payload (bytes as they will hit the wire), normalizes each candidate with the same `normalization_version`, digests it under the same key, and checks membership. Any hit → block, alert, fail the task closed, audit `dlp.block`.
- Normalization v1 is lossy but order-preserving (`CHEN/ALICE` ≠ `Alice Chen`). Every variant is digested separately.
- Candidate generation includes: deterministic spans (emails, phones, Luhn runs, IDs), capitalised token runs and their 1–3-token windows, digit runs with separators stripped, URL-decoded and base64-decoded segments (CometJacking encodes exfil in URLs).
- Exact strings are still used where they are not sensitive to the router (persona *surrogates* are fine to hold in clear; only *real* values are digested).

## Consequences

- The router never holds a real PAN, passport number or name in memory, yet can block them.
- The CI canary gate (ADR 0017) is the plaintext mirror of this tap: it can afford exact strings because canaries are synthetic. Both share the normalization rules through golden fixtures.
- Digest sets are rebuilt when a mapping is appended mid-task (incremental, same key).
