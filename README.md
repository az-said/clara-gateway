# Clara

**A trust gateway between an enterprise's employees and consumer AI agents.** The agent works on a **synthetic persona** inside a controlled browser; real values are substituted only at the final, policy-approved step. Masked to the agent, verified and transparent to the merchant.

![Clara demo](docs/media/demo.gif)

> **Try it in one command:** `make clara` — opens a dual-pane demo (what the employee sees vs. what the agent sees) against a fixture airline that includes a planted prompt-injection page. Needs Go + Chromium. No API keys, no external services.

**Stack:** Go (five gRPC services, buf/protobuf) · Rust masking engine (also builds to wasm) · Chromium worker (go-rod) · Next.js console
**Co-built with** [Vipul Divyanshu](https://github.com/vipuldivyanshu92).

## The problem

Consumer agents (Meta Muse, Instinct, ChatGPT Agent) are walking into enterprises on employees' personal accounts, carrying real names, credentials and cards into any site they touch. Blocking them at DNS drives usage underground; letting them through leaks identity and payment data. Amazon blocked Meta's agent for exactly this — it was unidentified. Clara's bet: don't hide the agent, **broker** it — a verified, pseudonymous principal the merchant can trust, with real data injected only at the last approved moment.

## How it works

```mermaid
flowchart LR
    E[Employee] --> G[gateway<br/>chat + approvals]
    G --> P[policy<br/>approval rules]
    G --> R[router<br/>agent drivers]
    R --> B[browser worker<br/>masked DOM projection]
    B --> S[(real site)]
    B <--> V[vault<br/>persona ↔ real]
    V <--> M[mask engine<br/>Rust · detect/tokenize/DLP]
```

- **Single execution boundary** — one place where persona values become real ones, nowhere else (ADR 0002)
- **Synthetic personas + one-time virtual cards** — the agent never sees a real identity or PAN (ADR 0004, 0033)
- **Egress DLP with keyed digests** — outbound traffic is scanned for real values without storing them (ADR 0015)
- **Canary gate in CI** — seeded synthetic identities; any appearance in agent-bound traffic fails the build (ADR 0017)
- **Fail-closed classification** — if the PII detector is unavailable, nothing flows (ADR 0007)
- **Signed audit chain + crypto-shred** — tamper-evident log; mapping tables are envelope-encrypted and shredded (ADR 0012)
- **Signed agent identity** — Web Bot Auth / RFC 9421 signature profiles, aligned with Visa TAP and Mastercard Agent Pay (ADR 0034, 0039)
- **Prompt-injection containment** — the demo's fixture airline includes a lure page; the persona holds (ADR 0027)

## What's inside

| Path | What it is |
|---|---|
| `services/gateway` | Employee-facing chat/approvals HTTP + Connect, iMessage bridge interface |
| `services/router` | Agent drivers (generic + consumer-agent heuristics) |
| `services/vault` | Persona ↔ real value store; DLP scan lives here |
| `services/policy` | Policy evaluation and human approval flow |
| `services/browser` | Chromium worker: masked-DOM projection, OTP handling, MCP surface |
| `services/clara` | The whole demo in one process |
| `engines/mask` | Rust: detection, tokenization, DLP, normalization (wasm target too) |
| `proto/` | Five gRPC APIs managed with buf; generated Go/Rust/TS is committed and drift-checked |
| `docs/adr/` | **39 architecture decision records** |
| `docs/threat-model.md`, `docs/soc2/` | Threat model and SOC 2 control mapping |

~18K hand-written lines of Go and Rust (plus committed, drift-checked protobuf bindings). CI runs proto lint/breaking/drift, race-enabled Go tests, Rust tests, a wasm32 check, TypeScript typechecks, and the canary leak gate on every push.

## Running the pieces

```
make build test     # everything compiles, all tests (-race)
make clara          # the full demo: fixture airline + worker + gateway on :8080
make mask-test      # Rust engine tests
make canary-scan    # prove no synthetic-identity leaks in the tree
```

## Status

Working proof-of-concept built in fall 2026 as the technical core of an enterprise-security venture. Source-visible for evaluation; no license is granted for reuse or redistribution.
