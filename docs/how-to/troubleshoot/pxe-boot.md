# PXE boot

## PXE server logs

View the Nixie output in the terminal running `just infra deploy production` (or `just testbed`).
To retry the install, run the metal unit again as the [deployment guide](../install/production/deployment.md) does
(with `HOMELAB_PXE_ADDRESS` while a machine is not yet recorded). A machine already recorded in `hosts.json` is never
installed again: to reinstall one, remove its entry first. How the boot works: [Nodes and
power](../../explanation/nodes-and-power.md#installing-a-node).

## Nodes not booting from the network

- Plug a monitor and a keyboard to one of the bare metal node if possible to make the debugging process easier
- Check that the machine running `nixie` is on the nodes' subnet. From WSL, Wi-Fi works once the Hyper-V firewall rules
  let `nixie`'s ports in, and `nixie` binds the address in `HOMELAB_PXE_ADDRESS` (Docker's bridges may otherwise take the
  broadcasts)
- Check if bare metal nodes are configured to boot from the network
- Check if Wake-on-LAN is enabled
- Check the controller's firewall config to make sure that the following ports are open:
    - UDP 67 and 68 for DHCP
    - UDP 69 for TFTP
    - UDP 4011 for the PXE boot service
    - TCP 80 for the boot files
    - TCP 5000 for the installer callback API
- Check if the servers are booting to the correct OS (NixOS installer instead of the previously installed OS), if not try to select it manually or remove the previous OS boot entry
- Examine the network boot process with [Wireshark](https://www.wireshark.org) or [Termshark](https://termshark.io)

Verify your authorized SSH keys and trusted host keys if provisioning succeeds but enrollment fails.
