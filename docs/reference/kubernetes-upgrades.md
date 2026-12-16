# Kubernetes upgrades

The homelab runs one Kubernetes minor everywhere: the sandbox's k3d image (`rancher/k3s` in
`infra/_modules/k3d/k3d.yaml`) and the nodes' k3s from nixpkgs (`k3s_1_<minor>` in
`infra/_modules/metal/flake/profiles/k3s-server.nix`). A patch can differ for a while: Renovate bumps the image as soon
as k3s releases, the nodes follow when nixpkgs packages it (their weekly lock). A minor moves both in one pull request,
one minor at a time on a running cluster, and waits for approval on Renovate's Dependency Dashboard
(`docs/how-to/operate/renovate.md`).

## Before a new minor

Each item is checked again at the bump: the versions below are what held on 2026-12-04 (k3s v1.37.3+k3s1 in the
sandbox, v1.37.2+k3s1 on the nodes, containerd v2.3.7-k3s1 in both).

- **Istio supports it.** Istio 1.32 supports Kubernetes 1.33 to 1.37: a new minor needs the Istio release that lists
  it (`system/istio-system`), bumped first.
- **nixpkgs packages it.** The nodes need `k3s_1_<minor>` on `nixos-unstable` (`nixos-26.05` stops at 1.36): change the
  attribute in `profiles/k3s-server.nix` together with the image.
- **The components allow it.** Read each one's support matrix at its pinned version: rook-ceph and the Ceph CSI
  drivers, kube-vip, Kyverno, CloudNativePG, Argo CD, cert-manager, External Secrets, Velero, the Trivy Operator.
  A component that does not list the minor is bumped first or holds the upgrade.
- **The CRDs and APIs.** `system/crds` comes from each chart (`scripts/vendor-crds`); a removed API version shows in
  `scripts/ci-check render` and `policy`. Kubernetes' deprecation guide lists what the minor removes.
- **containerd and seccomp.** When the new k3s brings another containerd, regenerate the base of Buildah's profile
  (`infra/_modules/metal/flake/seccomp/README.md`) and run the testbed's `TestbedSeccomp`.
- **The kubelet's flags.** `profiles/k3s-server.nix` and `k3d.yaml` pass the same flags (audit, `seccomp-default`,
  `pod-max-pids`, `service-account-extend-token-expiration`): check none is removed (`TestScanHardeningFlags`).
- **kube-bench.** The vendored `k3s-cis-1.11` maps to no benchmark for 1.37 already; check whether a newer benchmark
  covers the new minor (`docs/how-to/operate/cluster-scan.md`).
- **kubectl in images.** `alpine/kubectl` (Istio's watchdog, Velero) stays within one minor of the API server.

## Kubernetes 1.38

What is known ahead of it:

- **The cgroup driver comes from the runtime** (KEP-4033): the kubelet asks the CRI for it, which needs containerd 2.0
  or later. k3s 1.37 already embeds containerd 2.3.
- **cgroup v1 is removed** (KEP-5573): every node must run cgroup v2. The NixOS nodes do (systemd's unified hierarchy,
  NixOS's default), and so does the sandbox (WSL's kernel and Docker report cgroup v2 with the systemd driver).
- **Istio 1.32 does not list 1.38**: the upgrade waits for the Istio release that does.
- **nixpkgs has no `k3s_1_38`** yet.

## Order on a running cluster

1. Bump what must support the new minor first (Istio, the components above), each its own pull request.
2. One pull request moves the image and `k3s_1_<minor>` together; `just dev` proves the sandbox, `just testbed` the
   nodes (`lab cluster upgrade`: drain, `nixos-rebuild`, Ready, Ceph healthy, one node at a time).
3. Production follows through a release (`just infra deploy production`). A running cluster never skips a minor: two
   minors apart means two releases.
