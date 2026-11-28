# Clara threat model

Source: `the internal build plan` §3, §9, §10. This document is the working threat model; it is updated as phases land. Every mitigation names the invariant (I1–I6) or ADR it supports so tests can be traced back to threats.

## 1. What Clara protects

| Asset | Where it lives | Classification |
| --- | --- | --- |
| Employee identity (name, DOB, passport/ID, address, contact) | `clara-vault` persona records; employee's channel messages | PII |
| Merchant credentials, agent-account credentials | `clara-vault` (`Credential`) | Secret |
| Real payment cards | `clara-vault` (`Card`) | PCI (PAN, CVV) |
| Uploaded documents (passport scans), downloaded receipts | `clara-vault` files | PII / document |
| Real ↔ surrogate mapping tables | `clara-vault` (persona: persistent; task: ephemeral) | Key-equivalent: anyone holding them can reverse every surrogate |
| Key material (persona keys, task keys, DLP digest keys) | KMS-wrapped; memory-only in `vault`/`browser`/`mask` | Secret |
| Audit chain | `clara-policy`; optional JSONL at `CLARA_AUDIT_PATH` | Integrity-critical (SOC 2) |
| Capability tokens for agent ↔ browser sessions | Issued by `clara-router`, verified by `clara-browser` | Secret, short-lived |

## 2. Actors

| Actor | Trust | Notes |
| --- | --- | --- |
| Employee | Trusted for their own data | Authenticated via Clerk (web) or signed, enrolled channel identity (WhatsApp / iMessage) |
| Agent provider (model, vendor telemetry, memory, staff) | **Untrusted** | Receives only surrogates. Must never see a real value (I1) |
| Destination website | Trusted with the task's real data; **untrusted as content** | Must receive real data to do the job; its pages may contain prompt injection |
| Clara operators / infrastructure | Semi-trusted; **assume compromise** | Mapping tables per-session, envelope-encrypted, short-lived, crypto-shredded; pods sandboxed and ephemeral |
| Other tenants | Untrusted | Strict tenant and region isolation; no shared surrogates (I5) |
| Network attacker | Untrusted | mTLS everywhere; capability tokens scoped and expiring |

## 3. Trust boundaries

```
 employee ──(channel)──► clara-gateway ──► clara-router ──[egress DLP tap]──► agent provider
                                            │  ▲                              │
                                            ▼  │                              ▼
                                        clara-vault ◄──── clara-browser ◄── projection (MCP / worker HTTP / secure.clara.example)
                                            ▲              │  ▲
                                            │              ▼  │
                                        clara-mask       destination site   clara-policy ──► approvals ──► employee
```

- **B1 Agent boundary** (everything right of the DLP tap and the projection surfaces): only surrogates cross it, in either direction (tokenize out, detokenize in).
- **B2 PCI boundary** (`vault`, `browser`, `mask`): full PANs, CVVs and credentials exist only here. `router`/`gateway` get last4 and keyed digests (ADR 0015).
- **B3 Pod boundary**: each browser session is a sandboxed (gVisor/Kata) ephemeral pod with a per-task egress allowlist.
- **B4 Tenant/region boundary**: every record carries tenant and region; services reject mismatches (ADR 0011).

## 4. Threats and mitigations

| # | Threat | Mitigation | Verified by |
| --- | --- | --- | --- |
| T1 | Agent vendor logs/memorises/sells employee PII from the prompt, DOM, screenshots, files or final answers | All outbound surfaces tokenized; screenshots rendered from masked DOM (ADR 0008); synthetic documents for uploads; masked PDFs for downloads; persistent persona so memory is consistent (ADR 0004) | I1; canary gate (ADR 0017); OCR canary check on screenshots |
| T2 | Agent instructed by a malicious page to exfiltrate traveler details (PleaseFix, CometJacking) | Agent only holds surrogates, so exfil yields surrogates; decoy inbox/relay number receive the fallout (§6.5); egress allowlist blocks unexpected hosts | `skyfare` `/deals` → `/capture` test: capture log is canary-clean |
| T3 | Agent ignores `<duo_instructions>` and browses the real site itself | It has no real identity, credentials or card to use; the merchant rejects the persona; nothing real leaks. Instruction block is usability, not security | Design (ADR 0002); documented |
| T4 | Agent types a surrogate into the real site (e.g. persona name on the ticket) | Inbound detokenization with variant sets; unmatched suspicious strings near masked fields → `policy.ask` (§6.4) | I6; e2e asserts merchant receives real values |
| T5 | Same action applied twice (double booking / double charge) on retry | Monotonic per-session `seq`; duplicates acked without re-application | I2 |
| T6 | Payment, login or OTP executes without the employee's say-so | Action classification → `PAYMENT`/`AUTH`/`SECURE_INPUT` always get a recorded policy decision; hold queue; approval card shows real details to the owner only | I3; audit chain |
| T7 | Agent asks the employee for passwords / codes / CVV (social engineering by the agent, as documented against Instinct) | Instruction block forbids it; `request_secure_input` collects directly from the employee's channel or relay inbox and fills the real browser; vault autofill for saved logins | I3; Phase 3 tests |
| T8 | Clara infrastructure compromise: attacker reads mapping tables | Per-task and per-employee keys wrapped by local KMS stand-in (ADR 0038; production KMS/HSM); memory-only hot cache; TTL; crypto-shred at teardown so stale tables are unreadable | I4 (read-after-shred fails); wrap ≠ plaintext |
| T9 | Clara operator reads a real PAN or credential | Only `clara-browser`'s SPIFFE identity may call `GetCard`/`GetCredential`; every read audited; PAN never in logs/router/projection | B2; audit entries `vault.read` |
| T10 | Cross-tenant leakage: a surrogate or mapping from tenant A visible to tenant B; a surrogate that equals tenant B's real value | Tenant on every record; collision check against the tenant's real values, other surrogates and canaries at append time | I5 |
| T10b | Cross-vendor correlation of one employee via the persona (see T21) | Closed by Option B (ADR 0036): distinct persona per (employee, provider) | I5 |
| T11 | Browser pod escape / lateral movement from malicious web content | gVisor/Kata; no secrets in the pod beyond its own task keys; per-task egress allowlist; pod destroyed at teardown | B3; deploy review (Phase 4+) |
| T12 | Capability token theft lets a third party drive the session | Token scoped to (session, provider), expires with the session, verified by `clara-browser`; sessions are single-attach | Phase 3 tests |
| T13 | Audit tampering (delete the evidence of an unapproved payment) | Append-only, hash-chained entries; optional JSONL persist; `VerifyChain` RPC; exportable | Phase 5 tests; `CLARA_AUDIT_PATH` |
| T14 | PII in Clara's own logs, traces or metrics | All logs pass through `clara-mask` redaction before any sink; structured logging; canary gate over CI log artifacts | I1 |
| T15 | Classifier silently degraded (model missing) → regex-only masking | Fail closed; `detector_mode` on every response; audit shows it | ADR 0007 |
| T16 | Masking budget exhausted on a huge DOM → unclassified text reaches the agent | Deterministic stage always applied; `degraded` flag + `DegradedMasking` event; surfaced in audit | Phase 3 tests |
| T17 | Canvas/WebGL/images carry PII the text pipeline cannot see (avatars, scanned docs rendered by the site) | Blur `<img>` from authenticated origins and `<canvas>` regions by default; degraded-masking event | `skyfare` seat map |
| T18 | Consumer-account driver: agent vendor already knows the employee's real identity from pre-Clara use | Cannot be scrubbed; documented; production uses a Clara-controlled persona number as the agent identity | ADR 0009 |
| T19 | Employee's channel identity spoofed (someone texts Clara from a cloned number) | Signed channel identities bound at enrolment; approvals accepted only from the enrolled identity; high-value approvals can require the console | Phase 5 |
| T20 | Replay of an approval | Approval ids are single-use and expire; resolution recorded in the audit chain | Phase 5 |
| T21 | Two agent vendors (or their breaches) join their datasets on the shared persona identifier and build a cross-agent profile of one employee | Closed (ADR 0036 Option B). Same employee is a different persona, decoy inbox and relay number at each vendor. Residual: writing-style / itinerary inference (§5) | I5 |

## 5. Explicitly out of scope (tell users)

- **The destination website.** It receives the employee's real data because it must (and, from Phase 7, a signed Clara agent identity). Clara is masked to the agent and transparent to the merchant, never "stealth".
- **Quasi-identifiers inherent to the task** (itinerary, dates, employer name in a corporate-fare field, loyalty affiliations). Only PII is masked (ADR 0005). `privacy_level` is reserved for a stricter mode later.
- **Inference from writing style or task history.** An agent may guess who an employee is from how they write or what they book across tasks.
- **Agent vendor memory from before Clara** (T18).
- **Compromise of the employee's own device or channel account** (their phone, WhatsApp, Apple ID).

## 6. Residual risks accepted for now

- PCI scope includes `clara-vault` and `clara-browser` (and `clara-mask` in-process). Accepted; isolated to those services (§10). Virtual one-time cards (ADR 0033) can shrink the employee-PAN blast radius per task.
- The Jev stage (opt-in) sends candidate spans to TypeSafe. Disclosed per tenant.
- Pixel-aligned masked renders can differ from the real page where fonts fail to proxy; coordinate clicks could land wrong. Mitigation is fidelity testing (Phase 6), not a security control, because a mis-click never crosses B1.
