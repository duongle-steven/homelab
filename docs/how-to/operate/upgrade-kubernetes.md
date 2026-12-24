# Upgrade Kubernetes

The homelab runs one Kubernetes minor everywhere, and a running cluster moves one minor at a time. What each minor
needs from the components, and what 1.38 is known to change: [Kubernetes upgrades](../../reference/kubernetes-upgrades.md).

A new minor comes from Renovate's pull request `renovate/k3s`, which waits for approval on its Dependency Dashboard
([Renovate](renovate.md)). Approve it only after checking the reference page's list.

1. Bump what must support the new minor first (Istio, the components above), each its own pull request.
2. One pull request moves the image and `k3s_1_<minor>` together; `just dev` proves the sandbox, `just testbed` the
   nodes (`lab cluster upgrade`: the cluster settled for three minutes, drain, `nixos-rebuild`, Ready, Ceph healthy, one
   node at a time).
3. Production follows through a release (`just infra deploy production`). A running cluster never skips a minor: two
   minors apart means two releases.
