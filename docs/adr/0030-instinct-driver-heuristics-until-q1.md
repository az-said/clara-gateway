# ADR 0030: Instinct driver ships against BlueBubbles with a heuristic reply parser until Q1

- Status: Accepted
- Date: 2026-10-13

## Context

ADR 0009 says the Instinct driver spec is finalised only after the founder spike (Q1). The user chose to continue Phase 6 with Q1 still deferred ("try what works when we get there"). Transport is BlueBubbles (ADR 0028). CI must never talk to a real Mac or to Instinct.

## Decision

- `services/router/drivers/instinct` composes a **visible** `<duo_instructions>` block (projection URL, no credentials, text-only, `DONE:` completion) plus the masked `<task>`. Nothing is hidden.
- Replies are classified by heuristics: `DONE:` / booked+confirmation → final; `?` / "could you" / credential asks → question (relayed detokenized; employee answer tokenized on `SendMessage`); stop/cancel → cancel; else progress.
- CI uses an httptest BlueBubbles plus a stand-in that optionally drives `fixtures/mock-agent` on skyfare (the stand-in is not Instinct; it is the substitute until the founder spike).
- Voice calls stay out of scope. Prior Instinct memory of a real identity is still a documented residual risk (ADR 0009).

## Consequences

- When Q1 results land in `docs/spikes/instinct-feasibility.md`, replace the classifier patterns with the recorded phrasing. Do not expand product scope while waiting.
- Live Instinct on a founder Mac is a TODO (`CLARA_IMESSAGE_BRIDGE=bluebubbles`), not a CI path.
