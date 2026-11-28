# ADR 0024: Clara demo colocates vault, browser, router, and gateway; production is process-per-service

- Status: Accepted
- Date: 2026-10-13

## Context

Phase 4 needs `clara-router`, `clara-vault`, `clara-gateway` (web chat), the dual-pane console, and a booking through `clara-browser` on `skyfare`. Splitting those into separately deployed processes on day one would add gRPC wiring and SPIFFE before the demo path is proven. Phase 3 already colocated vaultmem and policyeval inside `clara-browser` (ADR 0020).

Live OpenMuse needs CopilotKit/OpenAI keys. CI cannot hold those. The scripted mock agent from Phase 3 is the first agent that completes a `skyfare` booking through the Clara path.

## Decision

- **Demo / CI:** `services/clara` (`clara-demo`) runs skyfare, `clara-browser` worker HTTP, in-process `vaultmem`, router, and gateway in one process. Shared `internal/audit.Log`. `make clara`.
- **Production shape (unchanged):** process-per-service over the protobuf contracts. `clara-vault` and `clara-router` already expose gRPC servers so the split is a deploy change, not an API change.
- **First agent in CI:** `fixtures/mock-agent` via the OpenMuse worker HTTP + MCP surface. Pointing the OpenMuse checkout at `clara-browser` is documented in `docs/openmuse.md` and is a founder/demo step once keys exist.
- **Adapters:** `/openmuse` and `/mock` both run the mock agent in this phase. A live OpenMuse adapter is a config change (`BROWSER_WORKER_URL` on their server), not a Clara code path.

## Consequences

- PCI isolation in Clara is logical (PAN stays in vaultmem + browser swap). Network isolation lands when vault is a separate process.
- Founder demos one binary; CI exercises the same stack.
