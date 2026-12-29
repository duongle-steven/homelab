# OpenBao, read through External Secrets

Secrets live in OpenBao, and workloads get them as Kubernetes Secrets that External Secrets (ESO) writes from it, one
`SecretStore` per namespace. Replaces: a global secret store of Kubernetes Secrets, and HashiCorp Vault.

## Context

The homelab needs an API to put generated credentials where an app reads them (a Kanidm client's secret, a database
password), access limited to each namespace's own paths, and an audit trail. Secrets made by OpenTofu (Cloudflare's
tokens, the WireGuard key) must reach the cluster too, and some secrets must rotate.

## Decision

- OpenBao (`platform/openbao`), the open-source fork of Vault: raft storage, a static seal whose key comes from
  OpenTofu (`infra/<env>/openbao`), configuring itself on first start.
- ESO reads it: `system/secret-store` renders a `SecretStore` `openbao` in every namespace, whose role reads only
  `<namespace>/*`. Roles accept only tokens with audience `openbao`.
- Generated secrets are `Password` generators pushed into OpenBao by `platform/generated-secrets` under
  `<namespace>/generated/` (`IfNotExists`), with no intermediate copy; OpenTofu's secrets arrive through namespace
  `infra-secrets` and `platform/infra-secrets`.

## Alternatives considered

- **Upstream's Bank-Vaults webhook,** injecting `bao:` references into pods: no Secret object at all, but no refresh
  of a running pod's values (rotation needs one) and no generated secrets; a webhook in every pod's admission.
- **Kubernetes Secrets alone:** no per-namespace policy beyond RBAC, no audit of reads, no generator.
- **SOPS or Sealed Secrets in git:** fine for static values, not for generated or rotated ones.

## Consequences

- ESO refreshes Secrets, so a rotation reaches readers (with a restart where the app reads at start).
- OpenBao configures itself only on its first start: `lab secrets reconcile`, in every production deploy, brings a running
  one's policies and roles in step with git (not `admin`'s, which stay by hand).
- OpenBao and its unseal key are the crown jewels: losing the raft data or OpenTofu's state loses every secret, so the
  raft snapshot is taken hourly and copied off-site daily.
- ESO's controller reads every Secret, so it never gets internet egress.

## What would change it

ESO or OpenBao losing maintenance, or Kubernetes' own secret encryption and audit making the extra layer unnecessary.

## Sources

- [OpenBao](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-17-openbao-design.md)
- [OpenTofu's secrets in the cluster](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-17-infra-secrets-design.md)
- [Generated secrets](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-21-generated-secrets-design.md)
- Upstream's decision records (khuedoan/homelab)
