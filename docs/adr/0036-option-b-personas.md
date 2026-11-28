# ADR 0036: Switch personas to Option B (per employee, provider)

- Status: Accepted
- Date: 2026-10-13
- Supersedes: the Option A half of [ADR 0004](0004-persona-scope-and-task-surrogates.md)

## Context

Q3 chose Option A (one persona per employee) to ship Phases 2–7. ADR 0004 kept `ProviderRef` on every persona RPC so the move was key-derivation only. Phases 2–7 are in place and no design partner has a long agent history, which is the window ADR 0004 named for the switch.

## Decision

- `personaKey(employee, provider)` in `clara-vault` (`internal/vaultmem`) and `engines/mask` (`generate::persona_key`). Same employee, different providers → different persona records, decoy inboxes, relay numbers, and HMAC keys.
- Same employee + same provider is stable across tasks (I5). Task keys remain per-task.
- No RPC or schema change. `GetOrCreatePersona` / `AppendPersonaMappings` / `ListDecoyMessages` already carry `ProviderRef`.
- Existing Option A records (keyed by employee only) are invalid. In-memory vault has none to migrate. A durable vault would re-issue and tell employees that agents will "forget" them.

## Consequences

- T21 / T10b close: two compromised vendors cannot join on a shared persona identifier.
- I5 is the wording in `the internal build plan` §11, not the Option A gloss.
- Clara / skyfare keep the Dana Cohen fixture mappings for the mock-agent path (`internal/seed`); those are demo constants, not the vault's per-provider records.
