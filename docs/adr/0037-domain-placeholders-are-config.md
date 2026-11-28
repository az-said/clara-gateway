# ADR 0037: Placeholder domains are configuration, not constants

- Status: Accepted
- Date: 2026-10-18

## Context

Q4 leaves `secure.clara.example` and `relay.clara.example` as placeholders until Railway endpoints exist. `docs/TODO.md` already required those hosts to be config once services landed, so swapping the real names is an env change, not a code hunt.

## Decision

- `CLARA_SECURE_ORIGIN` (default `https://secure.clara.example`) — projection URL when the caller does not pass a base, and `Signature-Agent` (ADR 0034).
- `CLARA_RELAY_DOMAIN` (default `relay.clara.example`) — decoy inbox domain in `clara-vault` and `clara-mask` generation.
- Clara still passes the worker listen address into `ProjectionURL`, so local demo URLs do not depend on DNS.
- Fixture persona email `dana.cohen.p3@relay.clara.example` stays a seed constant (mock-agent / skyfare), not deploy config.

## Consequences

- Railway cutover is `values.yaml` / env only. Product rename (Q4 name) still rewrites the instruction-block copy and the module path separately.
