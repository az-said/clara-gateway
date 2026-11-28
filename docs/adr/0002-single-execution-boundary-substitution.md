# ADR 0002: Single real browser, two mirrored views, boundary substitution (no record-and-replay)

- Status: Accepted (fixed by spec §2, §2.1, §13; do not reopen)
- Date: 2026-10-12

## Context

The founding brief describes "dual browser mirroring". Two architectures fit that phrase: (a) run the agent once with fake data, record its actions, replay them with real data; (b) run one real browser, show the agent a masked projection, and substitute values at the boundary in both directions.

## Decision

Option (b). Exactly one execution against the destination site, performed by `clara-browser`. The agent sees a masked projection (DOM, a11y tree, screenshots rendered from the masked DOM, masked downloads) and sends actions in; `clara-browser` detokenizes actions and applies each once. The only replay-shaped mechanism kept is the hold queue: an irreversible action is captured, policy-checked, approved, then applied once.

Replay is rejected because (1) the fake run must hit the real merchant (fraud-flagging, "stealth" posture the brief rejects) or a full merchant simulation; (2) DOM divergence between runs makes recorded selectors land wrong, with money attached; (3) the fake run needs a believable ending; (4) double latency.

## Consequences

- Security does not depend on the agent obeying instructions: it never holds a real value to leak (invariant I1).
- Pixel alignment between the masked render and the real page is a hard requirement (coordinate-based clicks map 1:1).
- Exactly-once action application needs sequence numbers and dedupe (invariant I2); see `clara.browser.v1.ActRequest.seq`.
