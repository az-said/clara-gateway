# clara-gateway

Web chat over HTTP, WhatsApp Cloud API webhooks, iMessage via `IMessageBridge` (BlueBubbles PoC, Sendblue behind the same interface — ADR 0028). Demo-auth cookie / `X-Clara-Demo` (ADR 0025). Dual-pane at `/`; JSON at `/v1/chat`, `/v1/tasks/{id}`, `/panes`, `/audit`, `/inbox`, `/approvals`, `/takeover`.

```sh
go run ./services/gateway/cmd/clara-gateway   # http://127.0.0.1:8080
```
