# Nodes patched by a weekly lock-file pull request, their store verified

Renovate bumps the nodes' `flake.lock` weekly in a pull request of its own, a release rolls it out, and each node
verifies its Nix store weekly; alerts fire when a node's packages are stale or its store fails. Replaces: nodes patched
only when someone remembered.

## Context

The nodes' packages (kernel, k3s, OpenSSH) need security updates. NixOS pins them in a lock file, so nothing updates
unless the lock moves. A tampered or corrupted store would otherwise go unnoticed.

## Decision

- Renovate's `lock-file-maintenance` for `infra/_modules/metal/flake/flake.lock`, weekly, alone in its pull request.
- A release rolls it to the nodes with `lab cluster upgrade`.
- Each node writes its nixpkgs' `lastModified` and a weekly `nix-store --verify --check-contents` result for
  node-exporter; `NodePackagesStale` (past 14 days), `NodeStoreVerifyFailed` and `NodeStoreVerifyMissing` alert,
  in production only.
- The verification runs at night, two hours apart per node, with reads capped.

## Alternatives considered

- **NixOS's `system.autoUpgrade` on each node:** unreviewed changes rolling at their own time, outside the release.
- **ClamAV or Wazuh on the nodes:** more cost than findings on immutable nodes.

## Consequences

- A security fix reaches the nodes within about a week plus a release.
- A failed verification is a reason to reinstall the node from the flake.

## What would change it

A vulnerability that cannot wait a week, which is a manual bump and a release.

## Sources

- [Node patches](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-27-node-patches-design.md)
