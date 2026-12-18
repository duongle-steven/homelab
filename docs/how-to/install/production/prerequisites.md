# Prerequisites

## Fork this repository

The repository is the source of truth for the homelab it deploys (GitOps), so run your own from a fork:

[:fontawesome-solid-code-fork: Fork duongle-steven/homelab](https://github.com/duongle-steven/homelab/fork){ .md-button }

It is itself a fork of [khuedoan/homelab](https://github.com/khuedoan/homelab), and has diverged from it.

By using this project you agree to [the license](../../../reference/license.md).


!!! summary "License TL;DR"

     - This project is free to use for any purpose, but it comes with no warranty
     - You must use the same [GPLv3 license](https://www.gnu.org/licenses/gpl-3.0.en.html)  in `LICENSE.md`
     - You must keep the copy right notice and/or include an acknowledgement
     - Your project must remain open-source

## Hardware requirements

### Initial controller

!!! info

    The initial controller is the machine used to bootstrap the cluster, we only need it once, you can use your laptop or desktop

- A **Linux** machine that can run Docker (because the `host` networking driver used for PXE boot [only supports Linux](https://docs.docker.com/network/host/), you can use a Linux virtual machine with bridged networking if you're on macOS or Windows).

### Servers

Any modern `x86_64` computer(s) should work, you can use old PCs, laptops or servers.

!!! info

    This is the requirements for _each_ node

| Component  | Minimum                                                                                                      | Recommended                                                                                  |
| :--        | :--                                                                                                          | :--                                                                                          |
| CPU        | 2 cores                                                                                                      | 4 cores                                                                                      |
| RAM        | 8 GB                                                                                                         | 16 GB                                                                                        |
| Hard drive | 128 GB                                                                                                       | 512 GB (depending on your storage usage, the base installation will not use more than 128GB) |
| Node count | 1 (checkout the [single node cluster adjustments](../../operate/single-node-cluster-adjustments.md) tutorial) | 3 or more for high availability                                                              |

Additional capabilities:

- Ability to boot from the network (PXE boot)
- Wake-on-LAN capability, used to wake the machines up automatically without physically touching the power button

### Network setup

- All servers must be connected to the same **wired** network with the initial controller
- You have the access to change DNS config (on your router or at your domain registrar)

## Domain

Production needs a domain whose DNS is on Cloudflare: cert-manager's DNS-01 challenge, external-dns and the Tunnel use
it. A cluster with no domain, or with another DNS provider, is a fork's change by hand
([the alternatives](external-resources.md#alternatives)).

## BIOS setup

!!! info

    You need to do it once per machine if the default config is not sufficent,
    usually for consumer hardware this can not be automated
    (it requires something like [IPMI](https://en.wikipedia.org/wiki/Intelligent_Platform_Management_Interface) to automate).

Common settings:

- Enable Wake-on-LAN (WoL) and network boot
- Use UEFI mode and disable CSM (legacy) mode
- Disable secure boot

Boot order options (select one, each has their pros and cons):

1. Only boot from the network if no operating system found: works on most hardware but you need to manually wipe your hard drive or delete the existing boot record for the current OS
2. Prefer booting from the network if turned on via WoL: more convenience but your BIOS must support it, and you must test it throughly to ensure you don't accidentally wipe your servers

!!! example

    Below is my BIOS setup for reference. Your motherboard may have a different name for the options, so you'll need to adapt it to your hardware.

    ```yaml
    Devices:
      NetworkSetup:
        PXEIPv4: true
        PXEIPv6: false
    Advanced:
      CPUSetup:
        VT-d: true
    Power:
      AutomaticPowerOn:
        WoL: Automatic  # Use network boot if Wake-on-LAN
    Security:
      SecureBoot: false
    Startup:
      CSM: false
    ```

!!! example "This homelab's HP EliteDesk Minis (800 G3, 800 G4)"

    Set on each machine in F10 (BIOS Setup), and checked from `nixie`'s installer in step 12b-1:

    - **BIOS updated** to HP's latest for the model (G3: `P21`, G4: `Q21`). One G3 shipped with `P21 Ver. 02.15` from
      2018, which kept no change made in F10 (Secure Boot, After Power Loss) until it was updated.
    - **Secure Boot off** ("Legacy Support Disable and Secure Boot Disable"): `nixie`'s iPXE is unsigned, and the
      firmware refused it with "Selected boot image did not authenticate".
    - **A BIOS administrator password** (Security → Administrator Password), kept in 1Password first: HP's business
      machines let root change the BIOS settings from the OS without one (HP's BCU and WMI), so a compromised node
      could boot the network first or turn AMT back on. It does not protect the disks (not encrypted), and a forgotten
      HP password is hard to reset *(user, 2026-12-10; was none)*.
    - **Intel AMT off** (Advanced → Remote Management): all three are vPro, and AMT was enabled though unprovisioned;
      root could provision it from the OS for a remote KVM that survives a reinstall. Checked from a node: no AMT SOL
      device (`lspci`'s `00:16.3`), and ports 16992/16993 closed.
    - **After Power Loss: Previous State**, so a node cut by an outage boots when the power returns.
    - **S4/S5 Wake on LAN: Boot to Network** (option 2 above) while installing: `nixie` wakes the machines it has not
      recorded and installs them. A node woken this way tries the network first; with no `nixie` answering it boots its
      NVMe about 75 seconds later. **Once every machine is in `hosts.json`, Boot to Normal Boot Order** *(user,
      2026-12-10)*: `nixie` never reinstalls a recorded machine, and booting the network first lets any LAN device wake
      a node into what a rogue PXE server offers. A reinstall then starts with F12 (or this setting, behind the
      password).
    - **Boot order:** the M.2 drive first, then IPv4 network boot; IPv6 network boot off, USB last or off.
    - **F12** starts a network boot by hand, if Wake-on-LAN does not; the startup menu (Esc) ignored one USB keyboard.

## Gather information

- [ ] MAC address for each machine
- [ ] OS disk name (for example `/dev/sda`)
- [ ] Network interface name (for example `eth0`)
- [ ] Choose a static IP address for each machine (just the desired address, we don't set anything up yet)
