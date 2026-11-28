# ADR 0004: Persistent persona per (employee, provider); task-scoped surrogates for everything else

- Status: Accepted (Option B landed 2026-10-13, [ADR 0036](0036-option-b-personas.md); originally Option A for Phases 2–7)
- Date: 2026-10-12, amended 2026-10-13

## Context

Closed agents (Muse, Instinct, ChatGPT Agent) have memory, and an employee has one account with each. If "Alice Chen" were a different fake name every task, the agent's memory would contradict itself. Values that are not part of the employee's identity (a colleague's name mentioned once) must not accumulate in a persistent record.

Two scopes for the persona were possible:

- **Option A — one persona per employee.** Alice is "Dana Cohen" to every agent. Simplest to build; one decoy inbox and relay number per employee. Two compromised vendors can join on the persona identifier (T21).
- **Option B — one persona per (employee, agent provider).** Alice is "Dana Cohen" to Muse and a different name to Instinct. A breach at one vendor cannot be joined with another vendor's data; costs N personas, decoy inboxes and relay numbers per employee.

## Decision

- **Option B.** `persona_value = Gen(type, HMAC(personaKey(employee, provider), canonical(real)))`. The persona is stored per (employee, provider) in `clara-vault`, encrypted under the per-employee key, shredded on offboarding (all providers).
- **The API already carries `ProviderRef`** on `GetOrCreatePersona`, `GeneratePersona`, `AppendPersonaMappings`, `ListDecoyMessages`. Callers must always populate it.
- **Task-scoped surrogates** for non-persona values use `HMAC(taskKey, canonical(real))` and are shredded with the task key at teardown.
- Collision rules: no surrogate may equal a real value in any vault record of the tenant, another surrogate, or a canary. Enforced by the vault at append time (`forbidden_surrogates` in `clara.mask.v1.TokenizeRequest`).

## Consequences

- I5: persona values are stable across all tasks for the same (employee, provider); they differ across providers; task surrogates differ across tasks; no two tenants ever share a surrogate.
- Switching from Option A changed every existing persona's values. Done before design partners had long-running agent histories (ADR 0036).
- Clara / skyfare still seed Dana Cohen mappings for the mock-agent fixture so the booking demo stays one known traveler.
