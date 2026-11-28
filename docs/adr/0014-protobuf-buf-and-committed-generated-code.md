# ADR 0014: Protobuf + gRPC via `buf`; generated code committed; dedicated request/response messages

- Status: Accepted (protobuf/gRPC/buf fixed by spec §4.2; the rest decided here)
- Date: 2026-10-12

## Context

Five services in Go, one engine in Rust, two TS front-ends. Contracts must be reviewable, breaking-change-checked and generate clients for all three languages.

## Decision

- One buf module at `proto/`, packages `clara.{common,mask,vault,policy,browser,router}.v1`. `buf lint` with `STANDARD`, `buf breaking` against `main`.
- Every RPC has its own `XxxRequest`/`XxxResponse` message (buf `RPC_REQUEST_RESPONSE_UNIQUE` / `RPC_RESPONSE_STANDARD_NAME`), even when it wraps a shared message. This costs one level of nesting and buys the ability to add fields to any response without touching others.
- **Generated code is committed** under `gen/` (Go grpc + connect, Rust prost/tonic, TS protobuf-es / connect-es). CI regenerates and fails on diff, so `go build` never needs `buf` installed and reviewers see contract changes in the diff. First consumers: `engines/mask` (Rust), `apps/console` (TS `RouterService` client), `services/gateway` (Connect handler wrapping the in-process router).
- Remote buf plugins pinned by version in `buf.gen.yaml`; no local `protoc`.

## Consequences

- `make proto` = lint + format + generate; `make ci` includes the generated-diff check.
- `UTF-8 byte offsets` are the span convention (`clara.common.v1.Span`) so Go, Rust and TS agree without grapheme logic.
