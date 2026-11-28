# ADR 0016: Monorepo with a single Go module at the root

- Status: Accepted (decided here); module path fixed 2026-10-13
- Date: 2026-10-12, amended 2026-10-13

## Context

Build prompt §11 fixes the directory layout. Go services could be one module or one per service; the team is small and services share generated code and internal libraries (canary, DLP, variants).

## Decision

- One Go module, `github.com/az-said/clara-gateway` (the repository's GitHub path), covering `services/`, `fixtures/`, `tools/`, `internal/` and `gen/go`. Per-service modules can be split later if build times or dependency isolation demand it; nothing in the layout prevents that.
- `internal/` holds Go libraries shared across services that are not part of any public contract (canary generation/scanning is the first).
- If the product name (Q4) ever changes the repository path, renaming is a mechanical `go mod edit -module` + `sed` + `buf generate`.
- `engines/mask` is its own Cargo crate; `apps/*` join a pnpm workspace when the first app lands.

## Consequences

- `go build ./...` and `go test ./...` at the root cover everything Go.
- The `skyfare` fixture and the `canary` tool are real Go packages with tests, not scripts.
