# deploy

Helm skeleton for the Phase 7 scale-out (ADR 0012, 0038). `templates/workloads.yaml` is a one-replica Deployment+Service per process. Not a production chart: no gVisor RuntimeClass, no KMS IAM, no ingress TLS. Fill `values.yaml` per environment (`domains.secureOrigin` / `domains.relayDomain` are Q4 placeholders, ADR 0037). Set `kms.masterKeySecret` to a cluster secret that holds `CLARA_KMS_MASTER_KEY`; leave empty for a process-ephemeral master. `audit.path` and `gateway.chatRate` map to `CLARA_AUDIT_PATH` / `CLARA_CHAT_RATE`. Secrets stay in the cluster secret store, never in git.
