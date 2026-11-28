# ADR 0001: Record architecture decisions

- Status: Accepted
- Date: 2026-10-12

## Context

`the internal build plan` fixes a number of architectural decisions (`DECISION` markers, §13) and requires an ADR for every further architectural choice the build makes. Decisions need to be findable later by engineers, auditors (SOC 2) and design partners.

## Decision

Architecture decisions live in `docs/adr/NNNN-slug.md`, numbered sequentially, one decision per file, using the sections Status / Context / Decision / Consequences. Decisions fixed by the build prompt are recorded here too (so the ADR log is the single place to look), with the prompt cited as the source. Reopening a `DECISION` requires a superseding ADR that links the original.

## Consequences

- Every ADR is scanned by the CI canary gate like any other file; ADRs never contain real PII (spec §9.3).
- `OPEN` questions from the prompt are tracked in `docs/open-questions.md` until answered, then promoted into an ADR.
