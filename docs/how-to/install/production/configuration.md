# Configuration

Open the [development shell](../../../explanation/development-shell.md), which includes all the tools needed:

```sh
nix develop
```

Everything that depends on where your homelab runs lives in `infra/production/cluster/config.json`; edit it:

- `domain`: your domain (apps are served as `<app>.<domain>`)
- `zone`: the Cloudflare zone holding it (the domain itself, or its parent for a subdomain such as `home.example.com`)
- `timezone`: your time zone (the charts receive it as `global.timezone`)
- `seed_repository`: the Git repository (your fork) the first install copies into Forgejo
- `vip`: the Kubernetes API address; `network.gateway`, `network.prefix_length`: your router and LAN prefix
- `service_vips`: the LAN addresses of the Gateway and wireguard, outside your router's DHCP range

Charts read these from there (`scripts/check-env-config` checks that none is written into a chart or app file). One setting still needs a hand edit, because its chart cannot take it from `config.json`: the time zone in `platform/renovate/values.yaml` (Renovate's schedule). The nodes read the time zone from `config.json`.

!!! example

    ```json title="infra/production/cluster/config.json"
    --8<--
    infra/production/cluster/config.json
    --8<--
    ```

Then list the machines in `infra/production/metal/hosts.json`: the address each node will have (not its current
one: the machines have no operating system yet) and the **lowercase, colon separated** MAC address of the interface it
boots from. `nixie` rewrites this file after each install: it adds the machine's `machine_id_hash` (commit it: a recorded
machine is never installed again) and keeps no other field.

In `infra/production/cluster/config.json`, set:

- `init_host`: the node that starts the cluster.
- `disk`: the disk every node installs on. Installation erases it, and the rest of the disk after the system becomes
  Ceph's OSD. A node whose disk differs names its own `disk` in `hosts.json`, but `nixie` drops that field at its next
  install, so prefer machines alike.
- `service_vips.dns`: Blocky's address, the DNS of the LAN and the tailnet (`docs/how-to/operate/lan-dns.md`). The
  nodes resolve over DNS over TLS to Quad9 and Cloudflare themselves (`infra/_modules/metal`), whatever the router does
  with UDP/53.

!!! example

    ```json title="infra/production/metal/hosts.json"
    {
      "homelab-1": {"ip": "192.168.0.11", "mac_address": "02:00:00:00:00:01"},
      "homelab-2": {"ip": "192.168.0.12", "mac_address": "02:00:00:00:00:02"},
      "homelab-3": {"ip": "192.168.0.13", "mac_address": "02:00:00:00:00:03"}
    }
    ```

Then review the diff (`git diff`), commit and push the changes.
