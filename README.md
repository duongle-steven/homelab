# Homelab

**[Features](#features) • [Get started](#get-started) • [Documentation](https://homelab.hoangduong.dev)**

[![tag](https://img.shields.io/github/v/tag/duongle-steven/homelab?style=flat-square&logo=semver&logoColor=white)](https://github.com/duongle-steven/homelab/tags)
[![checks](https://img.shields.io/github/actions/workflow/status/duongle-steven/homelab/checks.yaml?branch=dev&label=checks&style=flat-square&logo=githubactions&logoColor=white)](https://github.com/duongle-steven/homelab/actions/workflows/checks.yaml)
[![document](https://img.shields.io/website?label=document&logo=gitbook&logoColor=white&style=flat-square&url=https%3A%2F%2Fhomelab.hoangduong.dev)](https://homelab.hoangduong.dev)
[![license](https://img.shields.io/github/license/duongle-steven/homelab?style=flat-square&logo=gnu&logoColor=white)](https://www.gnu.org/licenses/gpl-3.0.html)

This project uses [Infrastructure as Code](https://en.wikipedia.org/wiki/Infrastructure_as_code) and
[GitOps](https://opengitops.dev) to provision, operate and update a self-hosted Kubernetes cluster at home, from bare
metal to the apps, with every change tested in a local sandbox first.

It is a fork of [Khue Doan's homelab](https://github.com/khuedoan/homelab), started from its NixOS rewrite, and has
since diverged: a security baseline (admission policy, runtime detection, audit logs, supply-chain signing), an ambient
service mesh with default-deny traffic, secrets in OpenBao, backups with an immutable off-site mirror, and its own
delivery road for the apps.

> **What is a homelab?**
>
> A homelab is a laboratory at home where you can self-host, experiment with new technologies, practice for
> certifications, and so on. For more information, see the [r/homelab introduction](https://www.reddit.com/r/homelab/wiki/introduction)
> and the [Home Operations Discord community](https://discord.gg/home-operations).

If you find a problem, please open [an issue](https://github.com/duongle-steven/homelab/issues).

## Overview

Project status: **ALPHA**. Production runs on real hardware at its test level: it may be wiped and reinstalled, and no
data it cannot lose lives on it yet. Expect breaking changes; releases carry upgrade notes.

### Hardware

- 3 × HP EliteDesk Mini (one 800 G4 with an `Intel Core i5-8500T`, two 800 G3 with an `Intel Core i5-7600T`):
    - RAM: `16GB` each
    - SSD: `256GB` NVMe each
- Every node is a Kubernetes server (etcd on all three) and a Ceph storage node, on a gigabit router; no UPS yet.

### Features

- [x] A catalog of self-hosted apps: chat, files, documents, budgeting, media, drawing, a start page...
- [x] Bare metal provisioning over the network (PXE) and declarative nodes (NixOS)
- [x] Kubernetes installation and rolling upgrades of the OS and Kubernetes, one node at a time
- [x] GitOps: everything in the cluster comes from this repository
- [x] A local sandbox and a multi-node testbed that run the same configuration and an end-to-end test suite
- [ ] Releases by tag, deployed only when the whole suite passed on that commit (in progress)
- [x] Dependency updates by pull request (Renovate), the nodes' packages included
- [x] Single sign-on with passkeys for every app and tool
- [x] Ambient service mesh with mutual TLS, default-deny ingress and egress
- [x] Secrets generated and rotated in the cluster, never in git
- [x] Policy at admission (Pod Security restricted, pinned images, signed images), runtime detection, audit logs
- [x] Certificates, DNS records and LAN DNS with ad blocking, all automated
- [x] Public apps through Cloudflare Tunnel (no open port at home), the rest on the LAN and the tailnet only
- [x] In-cluster CI building, signing and attesting images, progressive delivery (canary, blue-green)
- [x] Private container registry
- [x] Distributed storage and a highly available PostgreSQL
- [x] Monitoring, logs, traces and alerts to the phone
- [x] Backups off-site, mirrored into a locked bucket nothing in the cluster can delete
- [x] Power cut recovery, measured

### Tech stack

| Layer | Tools |
| :-- | :-- |
| Nodes | [NixOS](https://nixos.org), [K3s](https://k3s.io), [kube-vip](https://kube-vip.io), [OpenTofu](https://opentofu.org) and [Terragrunt](https://terragrunt.gruntwork.io) |
| Delivery | [Argo CD](https://argoproj.github.io/cd), [Helm](https://helm.sh), [Kargo](https://kargo.io), [Argo Rollouts](https://argoproj.github.io/rollouts), [Renovate](https://docs.renovatebot.com) |
| Network | [Istio](https://istio.io) (ambient mesh, Gateway API), [cert-manager](https://cert-manager.io), [ExternalDNS](https://github.com/kubernetes-sigs/external-dns), [Cloudflare](https://www.cloudflare.com) (DNS, Tunnel, R2), [Blocky](https://0xerr0r.github.io/blocky), [Tailscale](https://tailscale.com), [WireGuard](https://www.wireguard.com) |
| Identity and secrets | [Kanidm](https://kanidm.com) (through [kaniop](https://github.com/pando85/kaniop)), [OpenBao](https://openbao.org), [External Secrets](https://external-secrets.io) |
| Security | [Kyverno](https://kyverno.io), [Falco](https://falco.org), [Trivy](https://trivy.dev), [Sigstore cosign](https://www.sigstore.dev) |
| Storage and backups | [Rook Ceph](https://rook.io), [CloudNativePG](https://cloudnative-pg.io), [Velero](https://velero.io), [Backblaze B2](https://www.backblaze.com/cloud-storage) |
| Observability | [Prometheus](https://prometheus.io), [Grafana](https://grafana.com), [Loki](https://grafana.com/oss/loki), [Tempo](https://grafana.com/oss/tempo), [OpenTelemetry](https://opentelemetry.io), [Kiali](https://kiali.io), [ntfy](https://ntfy.sh) |
| Developer platform | [Forgejo](https://forgejo.org), [Argo Workflows](https://argoproj.github.io/workflows), [Argo Events](https://argoproj.github.io/events), [zot](https://zotregistry.dev), [Backstage](https://backstage.io), [Glance](https://github.com/glanceapp/glance) |
| Workstation | [Nix](https://nixos.org) dev shell, [just](https://just.systems), [k3d](https://k3d.io) for the sandbox, [Ginkgo](https://onsi.github.io/ginkgo) for the tests |

## Get started

- [Try it locally](https://homelab.hoangduong.dev/installation/sandbox/) without any hardware
- [Deploy on real hardware](https://homelab.hoangduong.dev/installation/production/prerequisites/)
- [Use the apps](https://homelab.hoangduong.dev/apps/)

## Contributing

Any contributions are greatly appreciated. Please see the [contributing guide](https://homelab.hoangduong.dev/reference/contributing/).

## License

Copyright &copy; 2020 - 2024 Khue Doan, &copy; 2026 Steven Le

Distributed under the GPLv3 License. See the [license page](https://homelab.hoangduong.dev/reference/license/) or `LICENSE.md` for more information.

## Acknowledgements

This fork stands on [Khue Doan's homelab](https://github.com/khuedoan/homelab) and
[its contributors](https://github.com/khuedoan/homelab/graphs/contributors). Thank you.

References:

- [Ephemeral PXE server inspired by Minimal First Machine in the DC](https://speakerdeck.com/amcguign/minimal-first-machine-in-the-dc)
- [ArgoCD usage and monitoring configuration in locmai/humble](https://github.com/locmai/humble)
- [README template](https://github.com/othneildrew/Best-README-Template)
- [Run the same Cloudflare Tunnel across many `cloudflared` processes](https://developers.cloudflare.com/cloudflare-one/tutorials/many-cfd-one-tunnel)
- [MAC address environment variable in GRUB config](https://askubuntu.com/questions/1272400/how-do-i-automate-network-installation-of-many-ubuntu-18-04-systems-with-efi-and)
- [Official k3s systemd service file](https://github.com/k3s-io/k3s/blob/master/k3s.service)
- [Official Cloudflare Tunnel examples](https://github.com/cloudflare/argo-tunnel-examples)
- [Initialize GitOps repository on Gitea and integrate with Tekton by RedHat](https://github.com/redhat-scholars/tekton-tutorial/tree/master/triggers)
- [SSO configuration from xUnholy/k8s-gitops](https://github.com/xUnholy/k8s-gitops)
- [Pre-commit config from k8s-at-home/flux-cluster-template](https://github.com/k8s-at-home/flux-cluster-template)
- [Diátaxis technical documentation framework](https://diataxis.fr)
- [Official Terratest examples](https://github.com/gruntwork-io/terratest/tree/master/test)
- [Self-host an automated Jellyfin media streaming stack](https://zerodya.net/self-host-jellyfin-media-streaming-stack)
- [App Template Helm chart by bjw-s](https://bjw-s-labs.github.io/helm-charts/docs/app-template)
- [Various application configurations in onedr0p/home-ops](https://github.com/onedr0p/home-ops)
