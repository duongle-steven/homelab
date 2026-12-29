# Roadmap

!!! info

    Current status: **ALPHA**. Production runs on its hardware at the test level: it may be wiped and reinstalled.

Each change is one step with its own design record (`docs/superpowers/specs/` in the repository) and is proven in the
sandbox before it reaches production.

## The three levels of production

- **Test:** from bare nodes, wiped and reinstalled freely. *Now.*
- **Early use:** every app in daily use, with data whose loss is acceptable; backups on.
- **Real production:** only after the whole threat model is closed (network segmentation included), with a gate before
  real data.

## Done

### Foundation

- NixOS nodes installed over the network, K3s on every node (all servers), kube-vip for the virtual IPs
- Infrastructure as code with OpenTofu and Terragrunt, state encrypted on Cloudflare R2
- Settings that depend on where the homelab runs in one file per environment
- Three environments: a one-node sandbox (k3d), a multi-node testbed of VMs, and production
- Rook Ceph storage, CloudNativePG for PostgreSQL
- Planned shutdown and recovery from a sudden power cut, measured

### Delivery

- Argo CD deploys everything from git; production reads only what is pushed to its own Forgejo
- Releases by tag: a candidate proven by the whole sandbox suite, then promoted, with upgrade notes
- A guarded deploy: only a release whose checks and sandbox passed, one minor version at a time
- Basic checks and the sandbox suite in GitHub Actions; scoped sandbox tests for each change
- Renovate opens dependency pull requests, the nodes' packages included
- Our own apps delivered through Kargo and Argo Rollouts (canary, blue-green), after a signature check
- An in-cluster CI (Argo Workflows and Events) that builds, signs and attests images into zot

### Network

- Gateway API on Istio; an ambient mesh with strict mutual TLS
- Default-deny ingress and egress, per namespace
- Public apps through Cloudflare Tunnel only, behind a rate limit and managed WAF rules
- LAN DNS with ad blocking (Blocky); the nodes resolve over DNS over TLS
- Remote access through Tailscale, its policy in OpenTofu
- Traffic between the nodes encrypted (WireGuard)

### Identity and secrets

- Kanidm with passkeys only, single sign-on for every app and tool
- OpenBao behind External Secrets: secrets generated in the cluster, never in git
- Every secret in a catalog, rotated on schedule or by command

### Security

- Detection in CI: secret scanning, IaC and image scanning, Go static analysis, workflow linting
- Kyverno enforcing Pod Security restricted, pinned images and allowed registries from the first deploy
- Audit logs of Kubernetes and OpenBao, with alerts
- CIS benchmark and cluster scans
- Image vulnerability scanning in the cluster, signed images
- Runtime detection with Falco
- `seccomp` by default on every pod
- The nodes' ports limited to the nodes; their egress to the family network blocked
- Weekly node patch checks and store verification

### Data

- Backups with Velero: hourly snapshots and daily off-site copies to R2
- An off-site mirror in a locked Backblaze B2 bucket that the cluster cannot delete from

### Observability and tools

- Prometheus, Grafana, Loki, Tempo and OpenTelemetry; Kiali for the mesh
- Alerts to ntfy and Telegram
- Backstage as the developer portal; Glance as the start page
- The blog, built and released through our own delivery road

### Documentation

- Guides for the apps, the tools and whoever runs the homelab; a tutorial touring the reader's own sandbox
- A decision record for each choice, and reference pages generated from the code
- Running this repository elsewhere: a staging guide with example files, and no owner named in the charts

## Now

- Our own apps on the delivery road, the first with a database of its own
- Keeping the household's choice of apps out of the public repository
- Fixes from running production at its test level

## Next, before real production

- A preflight in the deploy: passkeys on the accounts that matter, the router's settings, recorded checks of what no
  machine can verify
- Short-lived tokens from the CI to the registry instead of a password
- The backup design with a NAS
- Right-sizing requests and limits from production's numbers
- Network segmentation between the homelab and the family's devices

## Later

- Remote access through a cloud VPS: a WireGuard hub and Headscale
- Response to runtime detections (Falco Talon)
- Malware scanning of uploaded and downloaded files
- More apps: photos (Immich), the phone apps of OpenCloud, a searchable browsing history
- A UPS, when one is bought

## After production runs well

- Every chart's and app's values commented, with a generated reference per chart
- An interactive app that teaches this homelab, hosted on the homelab itself
