# clara-router

Task lifecycle, slash-prefix parse, tokenize + DLP tap, OpenMuse/mock adapters (Phase 4), Instinct messaging (Phase 6), and generic OpenAI/AG-UI/A2A adapters (Phase 7, ADR 0032). Official Dots/Muse APIs fail closed until published. Task keys are Option B (employee, provider). Every byte toward an agent is tokenized then `vault.ScanOutbound`. Package tests cover fail-closed official slugs, I1 on the OpenAI adapter, and cancel.

```sh
go run ./services/router/cmd/clara-router   # gRPC 127.0.0.1:50053
```
