# engines/mask

Rust crate + gRPC server implementing `clara.mask.v1.MaskService`. Stateless: every call carries key material and mappings. Compiles to wasm32 with `--no-default-features`.

```sh
cargo test --manifest-path engines/mask/Cargo.toml
cargo check --manifest-path engines/mask/Cargo.toml --no-default-features --target wasm32-unknown-unknown
CLARA_MASK_CLASSIFIER=test cargo run --manifest-path engines/mask/Cargo.toml --bin clara-mask-server
# listens on CLARA_MASK_LISTEN (default 127.0.0.1:50051)
```

## Pipeline (ADR 0007)

1. Site whitelist (`rules/sites/*.yaml`) — `skyfare.test` is first; `united.com` is a draft (ADR 0031).
2. Deterministic validators (email, phone, Luhn PAN, IBAN, IDs, labelled secrets, MRZ).
3. High-recall candidate proposer.
4. Laya ONNX (`ort` feature, `LAYA_MODEL_PATH`) or fail closed. `CLARA_MASK_CLASSIFIER=test` is an explicit test double, never a silent fallback (ADR 0019).
5. Jev second opinion — HTTP confirm/deny client when `CLARA_JEV_URL` is set (ADR 0035); otherwise fail closed if the request asked for it.
6. `always_mask` / `never_mask` overrides.

`detector_mode` is on every response.

## Also in this crate

- Persona generation (ADR 0004 / 0036 Option B: `personaKey(employee, provider)`) and task-scoped surrogates, with variant sets matching `internal/canary`. Decoy inbox domain is `CLARA_RELAY_DOMAIN` (default `relay.clara.example`, ADR 0037).
- `fakecard`: Luhn-valid decoy PAN, test-BIN and issued-BIN denylist.
- Tokenize / detokenize (Aho-Corasick, case-preserving counterparts).
- DOM-delta masking with classify budget (overflow is explicit deterministic-only).
- Egress DLP (`ScanEgress` + `internal/dlp` in Go); golden file `testdata/golden/dlp.json`.
- Synthetic passport PDF with a valid TD3 MRZ; download redaction (text-layer swap; images degraded).

Golden tests: `testdata/golden/variants.json` (Rust expand ⊇ Go canary variants), `testdata/golden/dlp.json` (normalize + HMAC).
