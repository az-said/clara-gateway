# clara-browser

Go service implementing `clara.browser.v1.BrowserService` plus the OpenMuse
Playwright-worker HTTP API and an MCP tool server (Phase 3, ADR 0020–0023).

```sh
WORKER_TOKEN=clara-dev-token-must-be-32-chars-min \
  go run ./services/browser/cmd/clara-browser
# HTTP worker+mcp: 127.0.0.1:8790
# gRPC BrowserService: 127.0.0.1:50052
```

One real Chromium page per session (rod, ADR 0003). Agent screenshots are
rendered from a projection page that only ever receives masked HTML (ADR 0008,
0023). Actions are applied exactly once (`seq`, I2). Payment clicks go through
the hold queue; the real card is substituted from the vault at submit (I6).
Passwords, OTP and CVV never transit the agent (`request_secure_input`).

Phase 6 web projection: `GET /s/<sid>?t=<token>` (embedded viewer), SSE
`/s/<sid>/stream`, POST `/s/<sid>/input` (ADR 0029). Capability token is HMAC of
the worker secret. Vite source lives in `apps/projection`.

E2E: `go test ./services/browser ./fixtures/mock-agent` against `skyfare`
(requires Chrome). Set `CLARA_SKIP_BROWSER=1` to skip the Chromium suite.
