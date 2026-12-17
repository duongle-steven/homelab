# RuntimeDefault seccomp for every pod, a narrow profile for Buildah

The kubelet's `seccomp-default` gives every pod that names no profile `RuntimeDefault`; the CI's Buildah step alone
gets a `Localhost` profile that adds the four calls it needs. Replaces: pods with no seccomp profile unless they named
one.

## Context

Pods that name no seccomp profile run unconfined: k3s's own, Istio's generated Gateways, anything a chart forgot.
Building images in a pod needs `unshare`, `mount`, `umount2` and `pivot_root`, which `RuntimeDefault`
refuses.

## Decision

- `seccomp-default` on the nodes and k3d.
- `homelab/buildah.json` (`infra/_modules/metal/flake/seccomp`): containerd's `RuntimeDefault` plus those four
  calls, placed on the nodes and mounted into k3d.
- In namespace `ci`, a native `MutatingAdmissionPolicy` gives Argo's build pod that profile, and a
  `ValidatingAdmissionPolicy` refuses `Localhost` profiles to every other pod there; Pod Security `baseline`
  refuses `Unconfined` everywhere.

## Alternatives considered

- **Unconfined for the build pod:** every system call for a pod running others' Containerfiles.
- **Privileged builds, or builds on the host:** worse.
- **Kyverno for the mutation:** both policies are native so they hold while Kyverno is down.

## Consequences

- A missed mutation leaves the build pod on `RuntimeDefault`, where the build fails rather than runs unconfined.
- The profile is regenerated and measured when a k3s bump changes containerd's default profile, or Buildah moves on.

## What would change it

Buildah working under `RuntimeDefault` in a user namespace, or builds moving out of the cluster.

## Sources

- [Buildah's seccomp profile](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-11-buildah-seccomp-design.md)
