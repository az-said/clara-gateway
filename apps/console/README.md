# apps/console

Next.js App Router dual-pane (agent persona vs merchant real), web chat, hash-chained audit stream, decoy inbox. Demo-auth via `clara-gateway` (ADR 0025); Clerk when keys exist.

```sh
make clara          # gateway at :8080 (HTML console is enough for the demo)
cd apps/console && npm install && CLARA_GATEWAY_URL=http://127.0.0.1:8080 npm run dev
```

The gateway also serves the same dual-pane at `http://127.0.0.1:8080/` so the Clara demo does not require Node.

Provider list uses the generated Connect-ES `RouterService` client (`apps/console/lib/router.ts` → `POST /clara.router.v1.RouterService/ListProviders`).
