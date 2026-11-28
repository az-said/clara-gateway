# ADR 0025: Demo-auth cookie for Clara; Clerk stays the production console IdP

- Status: Accepted
- Date: 2026-10-13

## Context

ADR 0003 / console README name Clerk as the console identity provider. There are no Clerk keys in CI, and the Clara demo must run `make test` without them.

## Decision

Phase 4 web chat authenticates with a demo session:

- `POST /v1/session` sets `clara_demo` cookie; `X-Clara-Demo: clara-demo` is accepted for tests and the Next.js console.
- Employee is `e-dev` in tenant `dev` (US).
- Clerk integration is deferred until keys exist (`docs/TODO.md`). APIs are already per-employee so swapping the authenticator does not change router/vault.

Do not put Clerk secret keys in the repo or in GitHub Actions.

## Consequences

- Dual-pane and audit APIs are real product surfaces behind a throwaway authenticator.
- WhatsApp / iMessage signed channel identities remain Phase 5.
