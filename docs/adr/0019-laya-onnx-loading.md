# ADR 0019: Laya is loaded from `LAYA_MODEL_PATH`; CI uses a fixture ONNX or an explicit test classifier; never a silent fallback

- Status: Accepted (decided here; Laya-via-ort is fixed by spec §6.1 / ADR 0007)
- Date: 2026-10-13

## Context

Phase 2 requires "deterministic + Laya ONNX". The production Laya PII expert (TypeSafe / Convai, ~421M, Apache-2.0 ONNX export) is too large to vendor and is not required to compile or test the rest of the engine. The engine must still fail closed when the model is missing.

## Decision

- `engines/mask` compiles the ONNX path behind the `ort` cargo feature. `LayaClassifier::load(path)` wraps `ort::Session`.
- Production: set `LAYA_MODEL_PATH` to the real checkpoint. No model → `DetectError::ModelUnavailable` on any request that did not set `deterministic_only`.
- Local / CI without weights: `CLARA_MASK_CLASSIFIER=test` selects `TestClassifier`, a rule-based double that is **never** a production fallback. The server logs a warning. Tests construct `Pipeline` with `TestClassifier` or `deterministic_only` explicitly.
- A tiny fixture ONNX (`engines/mask/models/laya-fixture.onnx`) may be added so the `ort` feature has a compile-and-run smoke test. It is a linear head over 16 hand-crafted features, not Laya, and must not be used in production (`detector_mode` still reports `WHITELIST_DETERMINISTIC_LAYA` because the neural *stage* ran; the model name is in logs).
- Jev remains a `SecondOpinion` trait; HTTP client is Phase 7 (ADR 0035).

## Consequences

- `cargo test -p clara-mask` (default features, no `ort`) covers the engine without downloading ONNX Runtime.
- `cargo test -p clara-mask --features ort` is optional in CI until the fixture model is committed.
- WASM builds use `--no-default-features` and have no neural stage.
