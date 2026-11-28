# ADR 0026: Router DLP calls vault.ScanOutbound so the HMAC key never leaves the PCI boundary

- Status: Accepted
- Date: 2026-10-13

## Context

ADR 0015 has the router match keyed digests of real variants. `internal/dlp.Scan` needs the HMAC key that produced those digests. `CreateTaskKeys` returns empty key material to the router. Handing the task key to the router would weaken the PCI story (the key plus a guessed PAN verifies membership).

## Decision

`clara-vault` / `vaultmem` expose `TokenizeOutbound`, `ScanOutbound`, and `DetokenizeInbound` (non-card). The router:

1. Gives the raw employee text to `TokenizeOutbound` (never logs the raw text).
2. Runs `ScanOutbound` on the masked bytes. Any hit → `DLP_BLOCK`, `dlp.block` audit, fail closed.
3. Detokenizes agent finals for the employee channel without `CARD_*` types.

`GetVariantDigests` remains for a future split where `clara-mask.ScanEgress` runs next to the vault. Clara does not copy KeyMaterial into the router.

## Consequences

- PAN, passport, and name strings used for HMAC never enter router memory except as already-masked prompt text (surrogates) and detokenized employee-facing names (not cards).
- When vault is a separate process, these three helpers become RPCs or stay as an in-process sidecar on the vault host.
