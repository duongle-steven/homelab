# Homelab

**[Features](#features) • [Get started](#get-started) • [Tutorial](https://homelab.hoangduong.dev/tutorial/) • [Documentation](https://homelab.hoangduong.dev)**

[![tag](https://img.shields.io/github/v/tag/duongle-steven/homelab?style=flat-square&logo=semver&logoColor=white)](https://github.com/duongle-steven/homelab/tags)
[![checks](https://img.shields.io/github/actions/workflow/status/duongle-steven/homelab/checks.yaml?branch=master&label=checks&style=flat-square&logo=githubactions&logoColor=white)](https://github.com/duongle-steven/homelab/actions/workflows/checks.yaml)
[![document](https://img.shields.io/website?label=document&logo=gitbook&logoColor=white&style=flat-square&url=https%3A%2F%2Fhomelab.hoangduong.dev)](https://homelab.hoangduong.dev)
[![stars](https://img.shields.io/github/stars/duongle-steven/homelab?logo=github&logoColor=white&color=gold&style=flat-square)](https://github.com/duongle-steven/homelab)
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
- [x] Rolling upgrades of the OS and Kubernetes, one node at a time
- [x] GitOps: everything in the cluster comes from this repository
- [x] A local sandbox and a multi-node testbed that run the same configuration and an end-to-end test suite
- [x] Releases by tag: only a commit the whole suite passed on is released, with its upgrade notes
- [x] Dependency updates by pull request (Renovate), the nodes' packages included
- [x] Single sign-on with passkeys for every app and tool
- [x] Ambient service mesh with mutual TLS, default-deny ingress and egress
- [x] Secrets generated in the cluster and rotated on schedule, never in git
- [x] Policy at admission (Pod Security restricted, pinned images, signed images), runtime detection, audit logs
- [x] Security checks on every pull request: secrets, workflows, Go code, images and infrastructure code
- [x] Certificates, DNS records and LAN DNS with ad blocking, all automated
- [x] Public apps through Cloudflare Tunnel (no open port at home), the rest on the LAN and the tailnet only
- [x] A road for our own apps: in-cluster CI, a private registry, signed images, canary and blue-green releases
- [x] A developer portal with the catalog, templates and these docs
- [x] Distributed storage and a highly available PostgreSQL
- [x] Monitoring, logs, traces and alerts to the phone
- [x] Backups off-site, mirrored into a locked bucket nothing in the cluster can delete, and restored by one command
- [x] Recovery from a power cut by itself, measured
- [x] Documentation with a hands-on tutorial, a record of each decision and pages generated from the code
- [ ] More apps, remote access of its own, and the rest of the [roadmap](https://homelab.hoangduong.dev/reference/roadmap/)

### Tech stack

<table>
    <tr>
        <th>Logo</th>
        <th>Name</th>
        <th>Description</th>
    </tr>
    <tr>
        <th colspan="3">Nodes</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.simpleicons.org/nixos"></td>
        <td><a href="https://nixos.org">NixOS</a></td>
        <td>Declarative operating system for the nodes, installed over the network</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/k3s.svg"></td>
        <td><a href="https://k3s.io">K3s</a></td>
        <td>Lightweight Kubernetes distribution</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/kube-vip.png?size=64"></td>
        <td><a href="https://kube-vip.io">kube-vip</a></td>
        <td>Virtual IPs for the API server and the load balancers</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/opentofu.svg"></td>
        <td><a href="https://opentofu.org">OpenTofu</a></td>
        <td>Infrastructure as code: nodes, Cloudflare, the tailnet, buckets</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/gruntwork-io.png?size=64"></td>
        <td><a href="https://terragrunt.gruntwork.io">Terragrunt</a></td>
        <td>Runs the OpenTofu units of each environment</td>
    </tr>
    <tr>
        <th colspan="3">Delivery</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/argo-cd.svg"></td>
        <td><a href="https://argoproj.github.io/cd">Argo CD</a></td>
        <td>GitOps: deploys everything in the cluster from git</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/helm.svg"></td>
        <td><a href="https://helm.sh">Helm</a></td>
        <td>The package manager for Kubernetes</td>
    </tr>
    <tr>
        <td><img width="32" src="https://raw.githubusercontent.com/akuity/kargo/28457cb2021f0e94ecbf8075a38450700d8a325c/ui/public/kargo-logo-head-only.png"></td>
        <td><a href="https://kargo.io">Kargo</a></td>
        <td>Promotes our own apps' releases</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/argoproj.png?size=64"></td>
        <td><a href="https://argoproj.github.io/rollouts">Argo Rollouts</a></td>
        <td>Canary and blue-green releases</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/renovate.svg"></td>
        <td><a href="https://docs.renovatebot.com">Renovate</a></td>
        <td>Dependency updates by pull request</td>
    </tr>
    <tr>
        <th colspan="3">Network</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/istio.svg"></td>
        <td><a href="https://istio.io">Istio</a></td>
        <td>Ambient service mesh with mutual TLS, and the Gateway API</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/cert-manager.svg"></td>
        <td><a href="https://cert-manager.io">cert-manager</a></td>
        <td>Certificate management</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/kubernetes-sigs/external-dns/raw/master/docs/img/external-dns.png"></td>
        <td><a href="https://github.com/kubernetes-sigs/external-dns">ExternalDNS</a></td>
        <td>Publishes the public routes' DNS records</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/cloudflare.svg"></td>
        <td><a href="https://www.cloudflare.com">Cloudflare</a></td>
        <td>DNS, Tunnel for the public apps, R2 for state and backups</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/blocky.svg"></td>
        <td><a href="https://0xerr0r.github.io/blocky">Blocky</a></td>
        <td>LAN DNS with ad blocking, over DoT and DoH</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/tailscale.svg"></td>
        <td><a href="https://tailscale.com">Tailscale</a></td>
        <td>Remote access without opening a port</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/wireguard.svg"></td>
        <td><a href="https://www.wireguard.com">WireGuard</a></td>
        <td>Fast, modern, secure VPN tunnel</td>
    </tr>
    <tr>
        <th colspan="3">Identity and secrets</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/kanidm.svg"></td>
        <td><a href="https://kanidm.com">Kanidm</a></td>
        <td>Identity: single sign-on with passkeys</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/pando85.png?size=64"></td>
        <td><a href="https://github.com/pando85/kaniop">kaniop</a></td>
        <td>Kanidm's groups and OAuth2 clients declared in git</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/openbao.svg"></td>
        <td><a href="https://openbao.org">OpenBao</a></td>
        <td>Secrets store and signing keys</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/external-secrets.png?size=64"></td>
        <td><a href="https://external-secrets.io">External Secrets</a></td>
        <td>Generates secrets into OpenBao and brings them to the apps</td>
    </tr>
    <tr>
        <th colspan="3">Security</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/kyverno.svg"></td>
        <td><a href="https://kyverno.io">Kyverno</a></td>
        <td>Policy at admission</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.simpleicons.org/falco"></td>
        <td><a href="https://falco.org">Falco</a></td>
        <td>Runtime threat detection</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.simpleicons.org/trivy"></td>
        <td><a href="https://trivy.dev">Trivy</a></td>
        <td>Image, IaC and cluster scanning</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/sigstore.svg"></td>
        <td><a href="https://www.sigstore.dev">Sigstore cosign</a></td>
        <td>Image signing and attestations</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/projectdiscovery.png?size=64"></td>
        <td><a href="https://github.com/projectdiscovery/nuclei">nuclei</a></td>
        <td>Weekly scan of the public apps</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/gitleaks.png?size=64"></td>
        <td><a href="https://github.com/gitleaks/gitleaks">Gitleaks</a></td>
        <td>Secrets in commits, on every pull request</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/zizmorcore.png?size=64"></td>
        <td><a href="https://github.com/zizmorcore/zizmor">zizmor</a></td>
        <td>GitHub Actions workflows, on every pull request</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/golang.png?size=64"></td>
        <td><a href="https://go.dev/blog/govulncheck">govulncheck</a></td>
        <td>Reachable vulnerabilities in the Go code, on every pull request</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/securego.png?size=64"></td>
        <td><a href="https://github.com/securego/gosec">gosec</a></td>
        <td>Go static analysis, on every pull request</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/aquasecurity.png?size=64"></td>
        <td><a href="https://github.com/aquasecurity/kube-bench">kube-bench</a></td>
        <td>CIS benchmark of the nodes, by hand</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/kubescape.png?size=64"></td>
        <td><a href="https://kubescape.io">Kubescape</a></td>
        <td>Cluster configuration scan, by hand</td>
    </tr>
    <tr>
        <th colspan="3">Storage and backups</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/rook.svg"></td>
        <td><a href="https://rook.io">Rook Ceph</a></td>
        <td>Distributed storage</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/cloudnative-pg.png?size=64"></td>
        <td><a href="https://cloudnative-pg.io">CloudNativePG</a></td>
        <td>Highly available PostgreSQL</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/velero.svg"></td>
        <td><a href="https://velero.io">Velero</a></td>
        <td>Backups and restores of the volumes</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/backblaze.svg"></td>
        <td><a href="https://www.backblaze.com/cloud-storage">Backblaze B2</a></td>
        <td>A locked off-site mirror of the backups</td>
    </tr>
    <tr>
        <th colspan="3">Observability</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/prometheus.svg"></td>
        <td><a href="https://prometheus.io">Prometheus</a></td>
        <td>Metrics and alerting</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/grafana.svg"></td>
        <td><a href="https://grafana.com">Grafana</a></td>
        <td>Dashboards</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/loki.svg"></td>
        <td><a href="https://grafana.com/oss/loki">Loki</a></td>
        <td>Logs, audit logs included</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/tempo.svg"></td>
        <td><a href="https://grafana.com/oss/tempo">Tempo</a></td>
        <td>Traces</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.simpleicons.org/opentelemetry"></td>
        <td><a href="https://opentelemetry.io">OpenTelemetry</a></td>
        <td>Collects logs and traces</td>
    </tr>
    <tr>
        <td><img width="32" src="https://raw.githubusercontent.com/kiali/kiali.io/a4bc60ca92b29bc241098c0c20b5b034d84fc2ae/static/apple-touch-icon-180x180.png"></td>
        <td><a href="https://kiali.io">Kiali</a></td>
        <td>A graph of the mesh</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/ntfy.svg"></td>
        <td><a href="https://ntfy.sh">ntfy</a></td>
        <td>Alerts to the phone</td>
    </tr>
    <tr>
        <th colspan="3">Developer platform</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/forgejo.svg"></td>
        <td><a href="https://forgejo.org">Forgejo</a></td>
        <td>Self-hosted Git service, the source production deploys from</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.simpleicons.org/argo"></td>
        <td><a href="https://argoproj.github.io/workflows">Argo Workflows and Argo Events</a></td>
        <td>In-cluster CI: builds, signs and attests images</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/zot-registry.svg"></td>
        <td><a href="https://zotregistry.dev">zot</a></td>
        <td>Private container registry</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/backstage.svg"></td>
        <td><a href="https://backstage.io">Backstage</a></td>
        <td>Developer portal: the catalog and templates</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/glance.svg"></td>
        <td><a href="https://github.com/glanceapp/glance">Glance</a></td>
        <td>The start page</td>
    </tr>
    <tr>
        <th colspan="3">Workstation</th>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.simpleicons.org/nixos"></td>
        <td><a href="https://nixos.org">Nix</a></td>
        <td>The development shell</td>
    </tr>
    <tr>
        <td><img width="32" src="https://cdn.simpleicons.org/just"></td>
        <td><a href="https://just.systems">just</a></td>
        <td>Command runner</td>
    </tr>
    <tr>
        <td><img width="32" src="https://github.com/k3d-io.png?size=64"></td>
        <td><a href="https://k3d.io">k3d</a></td>
        <td>The local sandbox cluster</td>
    </tr>
    <tr>
        <td><img width="32" src="https://raw.githubusercontent.com/onsi/ginkgo/master/docs/images/ginkgo.png"></td>
        <td><a href="https://onsi.github.io/ginkgo">Ginkgo</a></td>
        <td>The end-to-end test suite</td>
    </tr>
</table>

## Get started

- [Try it locally](https://homelab.hoangduong.dev/how-to/install/sandbox/) without any hardware
- [Deploy on real hardware](https://homelab.hoangduong.dev/how-to/install/production/prerequisites/)
- [Learn how it works](https://homelab.hoangduong.dev/tutorial/), one layer at a time, in your own sandbox
- [Use the apps](https://homelab.hoangduong.dev/apps/)

## Roadmap

See the [roadmap](https://homelab.hoangduong.dev/reference/roadmap/) and the [open issues](https://github.com/duongle-steven/homelab/issues).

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

## Stargazers over time

[![Stargazers over time](https://api.star-history.com/svg?repos=duongle-steven/homelab&type=Date)](https://star-history.com/#duongle-steven/homelab&Date)
