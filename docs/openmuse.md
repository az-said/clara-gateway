# Point OpenMuse at clara-browser

Clara integrates at OpenMuse's Playwright-worker HTTP API (ADR 0013). No OpenMuse agent or harness code changes.

Checkout (local): `/Users/vipuldivyanshu/workspace/camel/openmuse`.

## Run clara-browser

```sh
WORKER_TOKEN=clara-dev-token-must-be-32-chars-min \
  CLARA_POLICY_AUTO_RESOLVE=1 \
  go run ./services/browser/cmd/clara-browser
# HTTP worker+mcp: 127.0.0.1:8790
```

Or the Clara all-in-one (skyfare + worker + gateway console):

```sh
make clara
# console:     http://127.0.0.1:8080
# worker:      http://127.0.0.1:8790
# skyfare:     http://127.0.0.1:8099
```

## OpenMuse env

In `apps/server` (see `apps/server/src/config.ts`):

```
BROWSER_WORKER_URL=http://127.0.0.1:8790
WORKER_TOKEN=clara-dev-token-must-be-32-chars-min
```

Then start OpenMuse as usual (`pnpm --filter server dev`). Sessions, screenshots, `read`, and `input` hit Clara; title/url/text/PNG are masked.

## Conformance

OpenMuse's `tests/browser.test.ts` and `apps/worker/tests/lifecycle.test.ts` are the upstream suite. Clara mirrors the contract in `services/browser/openmuse_compat_test.go` and `worker_test.go` (health, UUID sessions, `{error:{code,message}}`, 1280×800 PNG, read cap). Run the upstream files against `BROWSER_WORKER_URL` when the checkout and keys are available; they are not vendored here.

## Without Clara (Clara split-screen, other half)

Point OpenMuse at the stock Playwright worker and send canary values from `testdata/canaries.json` (never real PII) to `skyfare` `/deals`. `/capture/log` should show the reals. That footage is the "raw agent" pane; Clara's decoy inbox is the "with Clara" pane.
