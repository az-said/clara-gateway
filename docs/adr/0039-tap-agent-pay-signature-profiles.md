# ADR 0039: Visa TAP / Mastercard Agent Pay as RFC 9421 signature profiles

- Status: Accepted
- Date: 2026-10-24
- Supersedes: the `Clara-Agent-Assertion` stand-in in ADR 0034

## Context

ADR 0034 shipped a Web Bot Auth subset plus a local `Clara-Agent-Assertion` and said to replace the assertion once Visa TAP / Mastercard Agent Pay published a calling convention. Both now have public material:

- Visa Trusted Agent Protocol (developer.visa.com, reference code at `github.com/visa/trusted-agent-protocol`): RFC 9421 over `("@authority" "@path")` with `created`, `expires`, `keyid`, `alg`, `nonce`, `tag`. Tag `agent-browser-auth` while browsing, `agent-payer-auth` at checkout. Reference agent sets `expires = created + 8 min`. Ed25519 or RSA-PSS-SHA256. Keys live in a network-run registry, looked up by `keyid`.
- Mastercard Agent Pay uses Web Bot Auth for agent authentication with the same two tags (Cloudflare, "Securing agentic commerce"); keys live in a Mastercard-run directory.

On the wire the two networks are the same profile; they differ in which directory holds the key. The Visa reference code is inconsistent with itself (`keyId` vs `keyid`, spaces after `;`, `agent-payment-auth` in one comment). We follow RFC 9421 / RFC 8941 serialization (`keyid`, no spaces), which a conforming verifier accepts.

Clara is not a registered Visa or Mastercard agent. A network keyid only means something once a founder registers Clara's public key; until then nothing may claim it.

## Decision

- `internal/agentauth` signs one RFC 9421 signature per merchant-bound navigation, chosen by profile (`CLARA_AGENT_IDENTITY`):
  - `web-bot-auth` (default): label `sig1`, components `("@authority" "@path")`, `tag="web-bot-auth"`, `keyid` = RFC 7638 JWK thumbprint of the Ed25519 key, plus `Signature-Agent` = `CLARA_SECURE_ORIGIN` (ADR 0037). Ephemeral key is acceptable here.
  - `visa-tap` / `mastercard-agent-pay`: label `sig2`, components `("@authority" "@path")`, `tag` = `agent-browser-auth` on navigate and `agent-payer-auth` immediately before the real card is substituted and the pay click applied. `keyid` = `CLARA_AGENT_KEYID` (the network-issued id); private key = Ed25519 seed from `CLARA_AGENT_KEY_FILE`.
- Every signature carries `created`, `expires` (`created + 8 min`, the TAP window), `alg="ed25519"` and a 32-byte random `nonce`. Nothing PII-shaped is signed or sent: only host, path and the params.
- `Clara-Agent-Assertion` is removed. The signature is the assertion.
- **Fail closed.** A network profile with a missing keyid or key file is a startup error recorded on the service; every navigate then returns `AGENT_IDENTITY` and no request leaves the browser. A signing failure at pay blocks the card substitution and the click. There is no fallback from a network profile to `web-bot-auth`.
- `agentauth.Verify` is the merchant-side check (tags per intent, window ≤ 8 min, clock skew 60 s, nonce replay cache, keyid → key lookup, Ed25519). Skyfare runs it against a trusted key directory so e2e asserts what a TAP-verifying merchant would see.

## Consequences

- Founders must register Clara's Ed25519 public key with Visa (TAP registry) and Mastercard (Agent Pay directory) and set `CLARA_AGENT_IDENTITY`, `CLARA_AGENT_KEYID`, `CLARA_AGENT_KEY_FILE` per environment. Keys never enter the repo (`docs/TODO.md`).
- Signatures are attached with Chromium extra HTTP headers, which are static per page: subresources and redirects after a navigate carry a signature over the navigated path. Merchants verifying only the top-level document (the TAP reference flow) are unaffected. Per-request signing through CDP Fetch interception is the follow-up if a merchant verifies every request.
- Clara does not yet serve `/.well-known/http-message-signatures-directory` at `CLARA_SECURE_ORIGIN`; `web-bot-auth` verifiers that fetch the directory cannot resolve the thumbprint until it does. Network profiles do not need it (the network hosts the key).
- Consumer-recognition and payment-container objects that the networks layer on top (e.g. Mastercard's ID token) need network credentials and are out of scope until registration.
