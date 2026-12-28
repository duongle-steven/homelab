# NixOS as the nodes' operating system

Every node runs NixOS, built from the flake in `infra/_modules/metal/flake`. Replaces: Fedora configured by Ansible
(upstream's earlier setup, and this fork's `metal/`).

## Context

With Fedora and Ansible, a manual change on a node could be forgotten in the playbooks, and a playbook failing halfway
was hard to roll back. Talos is smaller and made for Kubernetes, but it is a Kubernetes-only OS from one company.

## Decision

- NixOS, from the same flake for the testbed's VMs and production's machines; the nodes' settings come from
  `config.json` ([settings](settings-in-config-json.md)).
- The latest stable kernel while Ceph's AES256K keys need Linux 7.0 or later; back to an LTS kernel once one has them.
  Its series is named (`linuxPackages_7_3`) and moved by hand once the next one has point releases:
  `linuxPackages_latest` took 7.4 a week after its first release, while kernel.org still listed 7.3 as stable
  (2026-12-27).

## Alternatives considered

- **Talos:** smaller, with a better API for Kubernetes operations, but no general-purpose OS to keep if Kubernetes goes,
  and one company's project.
- **Fedora or another distribution with Ansible:** the drift and partial failures above.
- **Flatcar or another image-based OS:** atomic, but configured by Ignition once rather than declared and rebuilt.

## Consequences

- A system change goes through the NixOS configuration, so nodes stay reproducible; a rebuild is built before it
  switches, and the previous generation is a rollback.
- The same Nix serves the nodes and the dev shell ([dev shell](nix-dev-shell.md)), and configurations are tested on VMs
  before hardware.
- A larger system than Talos, with a larger attack surface, and rolling upgrades coordinated by `lab cluster upgrade`.

## What would change it

A need for an OS that Kubernetes vendors certify, or NixOS's kernel and k3s packages falling behind.

## Sources

- [Staging (the first NixOS nodes)](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-31-staging-design.md)
- Upstream's decision records (khuedoan/homelab)
