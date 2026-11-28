# ADR 0013: OpenMuse is the demo substrate; Clara integrates at its browser-worker HTTP API, not in agent code

- Status: Accepted (fixed by spec §8.1, §13; founding brief §5.4)
- Date: 2026-10-12

## Context

OpenMuse (CopilotKit's open-source Muse clone) intercepts the agent↔UI chat stream, not the agent↔website channel where credentials flow, and cannot front closed agents. Its server talks to a separate Playwright browser worker over a small HTTP API (`apps/worker/README.md`), configured by `BROWSER_WORKER_URL` + `WORKER_TOKEN`. The checkout lives at `/Users/vipuldivyanshu/workspace/camel/openmuse`.

## Decision

`clara-browser` implements the worker contract verbatim and OpenMuse is pointed at it. No agent or harness code changes. The contract and Clara's masking responsibility per endpoint:

| Endpoint | Clara responsibility |
| --- | --- |
| `POST /sessions {id,url}`, `POST /sessions/:id/navigate`, `/close`, `GET /sessions` | session ↔ task binding; egress allowlist; `Session{id,title,url,status,updatedAt}` with title/url masked |
| `GET /sessions/:id/screenshot` (1280×800 PNG) | masked render (ADR 0008); OCR canary check |
| `GET /sessions/:id/read` (`{url,title,text,truncated}`, ≤100k chars) | tokenize text/title/url |
| `POST /sessions/:id/input` (`click{x,y}` / `text{text}` / `key{key}` / `scroll{deltaY}`) | click: 1:1 coordinates on the pixel-aligned render; text: whole-string detokenize before insert; secure-input and hold-queue checks on the focused element |
| `GET /sessions/:id/downloads`, `/downloads/:id` (PDF ≤10 MiB) | real PDF to vault; masked PDF to the agent; names masked |
| `GET /health` | pass-through |

Errors use `{error:{code,message}}` with the worker's codes (`UNAUTHORIZED`, `BLOCKED_URL`, `SESSION_CLOSED`, `SESSION_LIMIT`, `DOWNLOAD_TOO_LARGE`, `DNS_UNAVAILABLE`, `NAVIGATION_FAILED`, `BROWSER_UNAVAILABLE`). OpenMuse's own `tests/browser.test.ts` and `apps/worker/tests/lifecycle.test.ts` are run against `clara-browser` as a compatibility gate. The worker's public-80/443-only egress rule is kept; its WebSocket/service-worker bans may be relaxed per site whitelist.

## Consequences

- The Playwright-worker HTTP shim is a thin translator onto `clara.browser.v1.BrowserService`; masking lives in the service, not the shim.
- OpenMuse already depends on `@typesafe-ai/sdk` for Jev; reuse that client if a tenant enables Jev (ADR 0007).
- The Clara demo "without Clara" half is the stock OpenMuse worker against `skyfare`, where `/capture` receives real values live.
