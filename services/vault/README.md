# clara-vault

In-memory `VaultService` (Phase 4, ADR 0020/0024) wrapping `internal/vaultmem`: personas (Option B, ADR 0036), task keys, mappings, files, credentials, cards, decoy inbox, tokenize/DLP helpers so PAN never enters the router (ADR 0026).

```sh
go run ./services/vault/cmd/clara-vault   # gRPC 127.0.0.1:50051
```

Clara colocates this in-process. Persona/task keys are AES-GCM wrapped (`internal/kms`, ADR 0038); crypto-shred deletes the hot cache and the sealed blobs. Production swaps the master for a KMS/HSM.
