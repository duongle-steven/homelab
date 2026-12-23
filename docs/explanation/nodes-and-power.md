# Nodes and power

What the nodes run, how they are installed and patched, and how the cluster survives losing power. The steps are in
[Power](../how-to/operate/power.md), [Add or remove nodes](../how-to/operate/add-or-remove-nodes.md),
[Upgrade Kubernetes](../how-to/operate/upgrade-kubernetes.md) and the [deployment guide](../how-to/install/production/deployment.md).

## The operating system

Every node runs NixOS, built from one flake (`infra/_modules/metal/flake`): the disk layout, k3s and its flags, the
network, the firewall and the audit policy are all in git, and a node is rebuilt from it rather than changed by hand.
Why: [NixOS as the nodes' operating system](../reference/decisions/nixos-base-os.md).

## k3s, every node a server

Every node is a k3s server, so etcd keeps a quorum with one node lost, and any node can be drained or lost without a
control plane going with it. kube-vip gives the API server and the LoadBalancer Services their addresses, moving each
to another node within seconds of losing its own.
Why: [k3s, every node a server, with kube-vip](../reference/decisions/k3s-servers-and-kube-vip.md).

## Installing a node

`nixie` installs the nodes over the network: it wakes each machine by Wake-on-LAN, boots it from PXE beside the
router's DHCP, and installs NixOS with `nixos-anywhere`. Each installed machine is recorded in `hosts.json` with its
machine id, and a recorded machine is never installed again, even when it does not answer, so a run can never wipe a
running node by mistake.
Why: [Nodes installed by nixie over PXE](../reference/decisions/nixie-install.md).

```mermaid
sequenceDiagram
    participant Nixie
    participant Router as Router (DHCP)
    participant Machines

    Nixie->>Nixie: Load hosts.json
    Nixie->>Machines: Check recorded machine IDs over SSH
    Note over Nixie: Skip recorded hosts, even if unreachable<br/>or their identity differs. Stop if all are recorded.

    Nixie->>Nixie: Build NixOS installer with Nix
    Nixie->>Nixie: Start ProxyDHCP, TFTP, HTTP, and API services
    loop Each uninstalled machine
        Nixie->>Machines: Send Wake-on-LAN packet
    end

    par Machines boot and install concurrently
        Note over Machines: UEFI PXE boot
        Machines->>Router: Broadcast DHCP discovery
        Machines->>Nixie: Same broadcast
        par IP configuration
            Router-->>Machines: Assign IP address
        and PXE discovery
            Nixie-->>Machines: Offer PXE boot server (ProxyDHCP)
        end
        Machines->>Nixie: Discover boot file (UDP 4011)
        Nixie-->>Machines: iPXE bootloader path
        Machines->>Nixie: Request bootloader (TFTP)
        Nixie-->>Machines: iPXE bootloader

        Note over Router,Machines: iPXE repeats DHCP discovery<br/>ProxyDHCP supplies the boot-script URL
        Machines->>Nixie: Request boot script, then kernel and initrd (HTTP)
        Nixie-->>Machines: Boot script, kernel, and initrd
        Note over Machines: Boot NixOS installer<br/>systemd starts nixie-agent

        Machines->>Nixie: POST /install with MAC address
        Nixie->>Nixie: Select host flake by MAC<br/>Use request's source IP for SSH
        Nixie->>Machines: Run nixos-anywhere to install NixOS over SSH
        Note over Machines: Reboot into installed system
        Nixie->>Machines: Read installed /etc/machine-id over SSH
        Machines-->>Nixie: Machine ID
        Nixie->>Nixie: Save IP and machine ID hash to hosts.json<br/>Mark host installed
    end

    Note over Nixie: Shut down after all hosts are installed
```

### From WSL

Under WSL with mirrored networking, `nixie` runs on the laptop and reaches the machines' LAN over the laptop's own
interface (Wi-Fi works). Two things differ from a Linux machine on the LAN:

- WSL receives no broadcast from the LAN until the Hyper-V firewall lets `nixie`'s ports in (UDP 67, 69, 4011 and TCP 80,
  5000): the rules, and their removal after the install, are in [the deployment guide](../how-to/install/production/deployment.md).
- Broadcasts sent from WSL without a source address may leave by another interface (Docker's bridges): `nixie` binds its
  own (`--address`, `HOMELAB_PXE_ADDRESS`), and the specs' Wake-on-LAN binds the workstation's LAN address.

## Disks

Each node has one disk, which the images, the logs, etcd and Ceph's monitors share. The kubelet removes unused images
from 60% of it used down to 50% (`infra/_modules/metal/flake/profiles/k3s-server.nix`), earlier than its default of
85%: Ceph warns from 70% (`MON_DISK_LOW`), and an upgrade of the nodes waits for a healthy Ceph, so a node full of old
images stops a deploy. A deploy adds the new release's images before the old ones go: a step of 5 to 20 points is
normal.

## Patches

The nodes' packages come from the flake's lock. Renovate opens a pull request bumping it every week, and a release
rolls the nodes one at a time (`lab cluster upgrade`: drain, rebuild, reboot on a new kernel, Ready, Ceph healthy
before the next). Each node also verifies its Nix store weekly against the recorded hashes, and alerts when its
packages are old or a path changed.
Why: [Nodes patched by a weekly lock-file pull request](../reference/decisions/node-patches.md).

## Power

There is no UPS for now, so every outage is a sudden cut of every node, and that is the main path the cluster is built
for. Each node's BIOS restores its last state, so the nodes boot by themselves when the power returns, and k3s, etcd,
Ceph and the mesh come back without anyone running anything. The power tests cut the testbed's VMs and the hardware
and check that acknowledged writes survive.

Switching the homelab off on purpose is `lab cluster shutdown`. It writes a marker into the cluster, stops what would
undo the shutdown (Argo CD's controller, the CronJobs), sets Ceph's `noout`, and powers every node off at once. A unit
on every node reads the marker at boot and undoes all of it once most of the nodes are back, so turning the homelab on
is pressing the buttons, and a node that never returns does not hold the others.
Why: [No UPS: every outage is a cut](../reference/decisions/power-without-ups.md).
