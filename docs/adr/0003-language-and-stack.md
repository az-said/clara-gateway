# ADR 0003: Go for services, Rust for the mask engine, TypeScript for front-ends

- Status: Accepted (fixed by spec §4.3)
- Date: 2026-10-12

## Context

Seven services plus two front-ends, one hot security-critical path, and a two-week demo target. The CDP driver, messaging clients and k8s tooling ecosystems differ sharply by language.

## Decision

- **Go** for every network service (`gateway`, `router`, `vault`, `policy`, `browser`): `rod` is the most mature CDP driver outside Node; WhatsApp and gRPC/k8s tooling are first-class; scale is per-session and I/O-bound.
- **Rust** only for `engines/mask`: stateless, hot-path, security-critical (Aho-Corasick over streaming DOM text, format-preserving generation, ONNX via `ort`, PDF/image redaction). Memory safety and no GC pauses matter there, and the crate compiles to WASM for later edge/in-browser use. Its API is one gRPC contract (`clara.mask.v1`).
- **TypeScript**: Next.js (App Router, Clerk) for the console; plain Vite + TS for the projection viewer, which must stay tiny and deterministic because the agent's own browser renders it.
- Fallback if a single language is ever mandated: Go everywhere with ONNX Runtime's C API. Never Rust everywhere.

## Consequences

- Protobuf/gRPC with `buf` is the inter-language contract (ADR 0014).
- Any PII-handling logic that must be identical in two places (variant expansion for the CI canary gate vs. the Rust engine) gets golden tests shared through fixtures, not duplicated by hand.
