# ADR 0029: Web projection is masked HTML over SSE + POST, served by clara-browser

- Status: Accepted
- Date: 2026-10-13

## Context

Phase 6 must expose `secure.clara.example/s/<sid>?t=<token>` for agents that can only drive their own browser (Instinct, hosted Dots/Muse). The prompt describes an rrweb-style stream and a WebSocket for input. Pixel fidelity matters; the viewer must stay tiny (ADR 0003: Vite + TS, no framework). Clara cannot depend on an npm runtime.

## Decision

- `clara-browser` serves the viewer at `GET /s/<sid>?t=<token>`. The token is HMAC-SHA256 of the worker secret and session id (32 hex chars). Instinct's browser cannot set `Authorization`.
- Masked frames are **SSE** (`GET /s/<sid>/stream?t=`). Input is **POST** `/s/<sid>/input` with the same OpenMuse click/text/key/scroll body already used by the worker shim. A single WebSocket can replace both later without changing the viewer contract.
- Frame payload is JSON `{html,url,title}` in `MaskedDomFrame.rrweb_event`. The HTML is already tokenized (same mapping table as MCP screenshot, ADR 0008). The viewer paints it with `iframe.srcdoc` at 1280×800 and overlays a capture layer so coordinates map 1:1.
- `apps/projection` is the Vite + TS source of that viewer. `services/browser/projection.html` is the embedded copy Clara serves so `make clara` needs no Node.
- Host `secure.clara.example` stays a placeholder until Q4 Railway domains (`CLARA_SECURE_ORIGIN`, ADR 0037); Clara uses the worker's listen address.

## Consequences

- p95 action→masked frame target is <500 ms for this surface (<300 ms remains MCP). Tests assert the fake-page path.
- gRPC `StreamMaskedDom` subscribes to the same frame publisher.
- Canary scan of each frame fail-closes to an empty document (`degraded=true`) rather than leaking.
