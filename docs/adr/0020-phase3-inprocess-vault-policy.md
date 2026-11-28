# ADR 0020: Phase 3 in-process vault and policy adapters; dedicated services in Phases 4–5

- Status: Accepted
- Date: 2026-10-13

## Context

`clara-browser` needs mappings, credentials, cards, files, and allow/ask/deny before `clara-vault` (Phase 4) and `clara-policy` (Phase 5) exist as network services. The protobuf contracts are already the API.

## Decision

Phase 3 ships:

- `internal/vaultmem`: memory-only `VaultService` semantics (persona + task mappings, files, credentials, cards, shred). No KMS envelope yet; crypto-shred is "delete the map entry" so I4-shaped tests can run.
- `internal/policyeval`: local evaluator + hold-queue resolver implementing `Evaluate` / `ResolveApproval` / `WaitApproval`. Payment and irreversible clicks return `ASK`; vault autofill `AUTH` and `SECURE_INPUT` that Clara already holds return `ALLOW` and still write an audit record.
- `internal/swap`: mapping-table tokenize/detokenize used on every agent-facing surface. `clara-mask` gRPC is optional (`CLARA_MASK_ADDR`) for discovering *new* spans; tests seed the vault and do not require the Rust process.

`clara-browser` depends on these as Go interfaces. Phase 4/5 replace the adapters with gRPC clients; the browser code does not change its call shapes.

## Consequences

- PCI isolation is logical in Phase 3 (PAN lives in `vaultmem` + browser + swap, never in worker JSON except last4-free masked text). Network isolation and SPIFFE land with the real vault.
- Worker HTTP and MCP are thin translators onto `BrowserService` (ADR 0013).
