# ADR 0007: Classification on Clara servers; whitelist first, deterministic, Laya local; Jev opt-in; never silent fallback

- Status: Accepted (fixed by spec §6.1, §9.3, §13)
- Date: 2026-10-12

## Context

The brief's "whitelist first, classifier as backstop" and the history of masking proxies (Navajo, CipherCloud) argue for explicit per-site rules over "AI will figure out every site". Neural detection is still needed for free text the employee types and for text outside declared fields.

## Decision

Ordered, auditable pipeline (`clara.common.v1.DetectionStage`):

1. Per-site field whitelists (`/rules/sites/<domain>.yaml`, central, versioned, shared across tenants) decide on supported sites; the classifier only sees text outside declared fields.
2. Deterministic validators (email, E.164/national phones, Luhn PANs, IBAN, passport/ID patterns, secrets, labelled fields, MRZ detection): probability 1.
3. High-recall candidate proposer (bounds recall; tested explicitly).
4. Laya via ONNX (`ort`) locally; per-type thresholds; calibrated.
5. Jev (TypeSafe API) only when the tenant enables it, only on low-confidence candidates, confirm/deny only (no offsets). Disclosed in the tenant agreement.
6. Per-tenant / per-employee always-mask / never-mask overrides.

All of it runs on Clara servers on the message the employee sent to Clara, before anything is composed for the agent.

**Fail closed**: if Laya is unavailable, `Classify`/`Tokenize` return an error; they never degrade to regex-only on their own. `detector_mode` is set on every response. `DETECTOR_MODE_DETERMINISTIC_ONLY_REQUESTED` is legal only when the caller explicitly asked for it (the DOM per-frame budget path, where the deterministic stage is always applied regardless).

## Consequences

- `rules/sites/skyfare.test.yaml` is the first rule file (Phase 2). The fixture documents its stable field names for it.
- Audit entries for `mask.*` events carry `detector_mode` so a degraded run is visible in the console.
