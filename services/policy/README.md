# clara-policy

Sentinel-style engine: `allow` / `ask` / `deny` for every browser action, approval cards with real details (never a full PAN), hash-chained audit, per-task egress allowlist (Phase 5).

`PAYMENT`, `AUTH`, and `SECURE_INPUT` always write `policy.decision` before the response returns (I3). Payment clicks `ASK`; vault-held AUTH/SECURE_INPUT `ALLOW` and still audit.

```sh
go run ./services/policy/cmd/clara-policy   # gRPC 127.0.0.1:50054
```

Clara colocates `internal/policyeval`. Auto-resolve stays on for scripted e2e; the console and `/v1/approvals` are the human path.
