# OpenTofu with Terragrunt, state encrypted on R2 with a lock

What must exist before or outside the cluster is OpenTofu, in Terragrunt units under `infra/<env>/`; production's
state is on Cloudflare R2 through its S3 API with a lock, encrypted by OpenTofu. Replaces: `external/`'s Terraform
modules.

## Context

Some things come before Argo CD or live outside the cluster: the nodes, the sandbox's k3d cluster, OpenBao's unseal
key, Argo CD's bootstrap, the Cloudflare zone, the tailnet, the backup buckets. Each needs its own credentials and
state, and some depend on others' outputs.

## Decision

- OpenTofu (not Terraform) with Terragrunt: one unit per concern (`cluster`, `metal`, `openbao`, `secrets`,
  `argocd`, `cloudflare`, `tailscale`, `backup`), its modules in `infra/_modules`.
- Every state is encrypted with OpenTofu's state encryption (`HOMELAB_STATE_PASSPHRASE`). The sandbox's and the
  testbed's are local in `.state/`; production's is on R2 through the S3 backend with `use_lockfile`, using
  credentials `lab infra state credentials` mints for an hour.
- Production's secrets reach OpenTofu only through `scripts/with-secrets` (from 1Password), which
  `just infra deploy production` runs itself through.

## Alternatives considered

- **Terraform:** its license is no longer open source; OpenTofu also has state encryption, which Terraform does not.
- **Crossplane** in the cluster: most of these resources must exist before the cluster, and the rest would put
  long-lived credentials for the public edge inside it.
- **A local production state:** lost with the workstation, and readable on it in plain text.

## Consequences

- Terragrunt orders the units by their dependencies and gives each its own state and providers.
- Losing the state passphrase loses access to the state, which holds OpenBao's unseal key: it is kept in 1Password.
- R2's API needs `cf auth login` with Account API Tokens enabled.

## What would change it

A move off Cloudflare (another S3 backend works the same way), or the cluster managing its own outside resources.

## Sources

- [Infra](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-16-infra-design.md)
- [State on R2](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-18-state-r2-design.md)
- [State through R2's S3 API with a lock](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-18-state-s3-lock-design.md)
- [Workstation secrets](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-05-workstation-secrets-design.md)
- Upstream's decision records (khuedoan/homelab)
