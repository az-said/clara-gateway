# fixtures/mock-agent

Scripted agent that drives `clara-browser` over MCP tools (and captures
`GET /sessions/:id/read` + screenshot via the OpenMuse worker HTTP API).

Used by `services/browser` e2e tests against `skyfare`. Every agent-bound
payload is written to `$CLARA_EGRESS_CAPTURE_DIR` by `clara-browser` for the I1
canary gate.
