# Decision records

A decision record says why a part of the homelab is the way it is today: the context, the decision, the alternatives
weighed, the consequences, and what would change it. There is one record per decision that holds now. When a later step
replaced a decision, its record describes the one in force and names what it replaced.

The records are consolidated from the design specs, which stay in the repository as history under
[`docs/superpowers/specs/`](https://github.com/duongle-steven/homelab/tree/master/docs/superpowers/specs). A spec records
one step, and a later step may have changed it, so the record, not the spec, is the current answer. Where this homelab
holds the same decision as upstream ([khuedoan/homelab](https://github.com/khuedoan/homelab)), the record carries
upstream's reasoning and says so.

The [Explanation](../../explanation/index.md) pages say how each area works and link here for the why.

## GitOps

- [Wrapper charts synced by ApplicationSets](wrapper-charts-and-applicationsets.md): each component is a small Helm
  chart in git, rendered and checked offline, that Argo CD syncs through two ApplicationSets.
- [Each app is one app-template values file](apps-as-app-template-values.md): every app is one values file for app-template, deployed by one ApplicationSet.
- [Argo CD bootstrapped by OpenTofu, reading what it knows from its cluster Secret](argocd-bootstrapped-by-opentofu.md): OpenTofu installs Argo CD and writes the cluster Secret its ApplicationSets read.
- [Every CRD from system/crds, applied before the ApplicationSets](crds-outside-the-components.md): every CRD comes from system/crds, applied before anything uses it.
- [Where the homelab runs lives only in config.json](settings-in-config-json.md): the domain, addresses and other per-environment settings live in one file.
- [OpenTofu with Terragrunt, state encrypted on R2 with a lock](opentofu-and-terragrunt.md): what comes before or outside the cluster, with encrypted state on R2.
- [Production syncs Forgejo, updated only by a verified push](production-reads-forgejo.md): production syncs its own Forgejo, which only a verified deploy updates.
- [Releases are proven tags, and production deploys them](releases-by-tag.md): trunk-based work, proven release tags,
  and production deploying them.
- [`just` for recipes, `lab` only for commands with state and decisions](just-and-lab.md): recipes in just, and a Go CLI only for commands worth tests.
- [Every tool from the flake's dev shell](nix-dev-shell.md): every tool pinned in the flake's dev shell.

## Network

- [k3s's own networking: Flannel, kube-proxy and its network policy](k3s-networking-defaults.md): k3s's Flannel, kube-proxy and network policy, with Istio on top.
- [Istio's ambient mesh, with strict mTLS](istio-ambient-mesh.md): strict mTLS between pods without sidecars.
- [Gateway API, served by Istio, with no Ingress objects](gateway-api-on-istio.md): routes on two Istio Gateways, LAN and public.
- [Default deny, both ways](default-deny.md): nothing in or out unless a policy allows it.
- [The public path only through Cloudflare's Tunnel, to an allow-list](public-path-through-cloudflare.md): public apps only through a Cloudflare Tunnel to an allow-listed Gateway.
- [Blocky for the LAN's names, strict DoT on the nodes](lan-dns-blocky.md): LAN names and filtering from Blocky; the nodes resolve over strict DoT.
- [Traffic between nodes encrypted, and the nodes' cluster ports closed to others](node-traffic-encrypted.md): WireGuard between the nodes, their cluster ports closed to other devices.
- [Remote access through Tailscale, managed by OpenTofu, until Headscale](tailnet-for-remote-access.md): Tailscale, configured by OpenTofu, until Headscale.
- [The outward features stay required](outward-features-required.md): Cloudflare, Tailscale, R2 and B2 required; a fork changes providers by hand.
- [An app's address can stay out of git](private-app-addresses.md): git holds a stand-in, production's name comes from outside.

## Secrets

- [OpenBao, read through External Secrets](openbao-behind-eso.md): secrets in OpenBao, read into each namespace by External Secrets.
- [Every secret in a catalog, rotated by its own official method](rotation-catalog.md): every secret listed, rotated by command or on a schedule.

## Identity

- [Kanidm as the identity provider, configured in git, with apps on its OIDC](kanidm-oidc.md): Kanidm's clients and groups in git, apps on its OIDC.
- [Passkeys are the only credential for people](passkeys-only.md): people sign in only with passkeys.

## Security

- [A threat model orders the security work](threat-model.md): one threat model, its gaps closed step by step.
- [Kyverno enforcing at admission from the first deploy](kyverno-enforce.md): policies refuse at admission from the first deploy, exceptions only through git.
- [Our images signed and verified at admission; every image scanned](signed-images.md): our images signed and verified, every running image scanned.
- [RuntimeDefault seccomp for every pod, a narrow profile for Buildah](seccomp-default.md): RuntimeDefault for every pod, one narrow profile for image builds.
- [Falco detects at runtime and alerts; it responds to nothing](runtime-detection-falco.md): Falco alerts on what containers do, and acts on nothing.
- [The API server's and OpenBao's audit logs in Loki, alerted by its ruler](audit-logs-in-loki.md): who did what, from the API server and OpenBao, alerted from Loki.

## Observability

- [Loki, Tempo and the OpenTelemetry Collector for logs and traces](logs-and-traces.md): Loki and Tempo, fed by OpenTelemetry Collectors.
- [Kiali as a read-only view of the mesh](kiali-read-only.md): a read-only graph of the mesh for admins.

## Storage

- [Rook-Ceph on the nodes' own disks](rook-ceph.md): replicated volumes on the nodes' own disks.
- [Velero backs up volumes; restore is a command; a new cluster starts read-only](velero-volume-backups.md): volumes backed up daily off-site, restored only by command.
- [A second, locked copy of the backups at another provider](locked-backup-mirror.md): a second copy at another provider that the cluster cannot delete.
- [Forgejo on CloudNativePG](forgejo-on-cloudnative-pg.md): the cluster's forge on a PostgreSQL cluster that fails over.

## CI and delivery

- [This repository's CI on GitHub Actions, in the dev shell](ci-on-github-actions.md): this repository's checks on GitHub Actions, the sandbox on a label and for releases.
- [Argo Workflows and Argo Events for the in-cluster CI](argo-workflows-ci.md): the golden path for repositories in Forgejo org ci.
- [Our apps promoted by Kargo and released by Argo Rollouts](kargo-and-rollouts.md): our apps promoted by Kargo after a signature check, released progressively.
- [Backstage as the portal: a generated catalog, these docs, admin-only templates](backstage-portal.md): a generated catalog, the docs and admin-only templates.
- [Renovate on GitHub Actions, through a GitHub App](renovate-on-github-actions.md): dependency updates from a workflow, the cluster only watching it.
- [Renovate for our own apps, in the cluster](renovate-for-apps.md): a nightly run on Forgejo that can write no default branch.

## Nodes

- [NixOS as the nodes' operating system](nixos-base-os.md): NixOS on every node, from one flake.
- [Nodes installed by nixie over PXE](nixie-install.md): nodes installed over PXE by nixie, recorded so none is reinstalled by mistake.
- [k3s, every node a server, with kube-vip](k3s-servers-and-kube-vip.md): k3s with every node a server, kube-vip for addresses.
- [No UPS: every outage is a cut, and the cluster recovers by itself](power-without-ups.md): no UPS; the cluster recovers from a cut by itself.
- [Nodes patched by a weekly lock-file pull request, their store verified](node-patches.md): the nodes patched weekly by pull request, their store verified.

## Testing

- [Three environments: the sandbox, the testbed and production](three-environments.md): a one-node sandbox, a three-VM testbed, and production.
- [Ginkgo specs on a cluster, selected by what changed; offline tests by package](ginkgo-e2e-with-scopes.md): cluster specs selected by what changed, offline tests by package.
