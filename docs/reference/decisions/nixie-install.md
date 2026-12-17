# Nodes installed by nixie over PXE

A node is installed by nixie, which serves PXE from the workstation and installs NixOS from the flake; machines it
installed are recorded in `hosts.json` and never reinstalled by accident. Replaces: Ansible with a PXE server in Docker
Compose (upstream's earlier setup).

## Context

Bare-metal installs need a network boot, a DHCP answer beside the router's, and an installer that knows the target
configuration. The earlier setup was hard to test and debug, and Docker's host networking got in the way.

## Decision

- nixie (upstream's tool, from its flake input) serves PXE beside the router's DHCP and installs from the node's NixOS
  configuration; `lab cluster enroll` and `kubeconfig` take over once a node is up.
- Each environment's install record is `infra/<env>/metal/hosts.json` (committed for production), so a recorded
  machine is skipped.
- Wake-on-LAN starts the machines; the testbed's VMs play it with `scripts/testbed-wake`.

## Alternatives considered

- **Ansible with Kickstart:** the earlier setup.
- **nixos-anywhere alone:** installs over SSH, but needs an OS already running on the machine.

## Consequences

- One binary, made for NixOS, with a test suite in QEMU; the same installer serves VMs and hardware.
- From WSL, Hyper-V's firewall must let nixie's ports in.

## What would change it

Machines that boot from a remote image (iPXE over HTTPS, or a cloud provider), or nixie no longer maintained.

## Sources

- [Staging (the first NixOS nodes)](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-31-staging-design.md)
- [Production nodes](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-11-production-nodes-design.md)
- Upstream's decision records (khuedoan/homelab)
