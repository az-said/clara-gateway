# SOC 2 control mapping (artifact, not a certification)

Clara is not SOC 2 certified. This table maps Trust Services Criteria to mechanisms already in the codebase so an auditor can start from evidence, not slides.

| Criterion | Clara mechanism | Evidence |
| --- | --- | --- |
| CC6.1 logical access | Demo-auth until Clerk (ADR 0025); channel HMAC enrolment; worker Bearer token; projection HMAC `t=`; chat intake 120/min (ADR 0038) | `GET /v1/audit/export`; gateway 429 test |
| CC6.6 encryption | Local AES-GCM envelope wrap of persona/task keys (`CLARA_KMS_MASTER_KEY`); crypto-shred I4 (ADR 0012, 0038) | wrap ≠ plaintext; `ShredTask` then `GetTaskMappings` fails |
| CC7.2 monitoring | OpenTelemetry planned (ADR 0012); canary gate I1 on every CI run | `make canary-scan`; `artifacts/agent-egress` |
| CC8.1 change | ADRs numbered; buf breaking; generated code drift job | `docs/adr/`; `.github/workflows/ci.yml` |
| PI1.1 processing integrity | Hash-chained audit; optional JSONL at `CLARA_AUDIT_PATH`; I2 exactly-once `seq`; I3 payment/auth/secure_input on chain | `GET /v1/audit/export`; `internal/audit.Verify` |
| C1.1 confidentiality | Mask PII only; DLP tap; PCI isolated to vault+browser; Jev opt-in disclosed | I1 canary gate; ADR 0026, 0035 |
| P1.1 privacy / DSAR | `ShredEmployee` destroys per-employee key | vault tests |

Export: `GET /v1/audit/export?task=` returns verified JSONL. Payloads are already redacted; the export path does not see PANs.

Region: US-only at launch (ADR 0011). HIPAA out of scope.
