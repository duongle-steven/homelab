# VPN setup

The catalog has two: [Tailscale](https://tailscale.com), whose tailnet OpenTofu configures, and
[WireGuard](https://www.wireguard.com), which needs a port forwarded to the home (behind a CGNAT, only step 13's VPS
can give it one). Why the tailnet: [Network and mesh](../../explanation/network-and-mesh.md#from-outside-the-house).

## Tailscale (requires third-party account)

The tailnet's policy, settings and DNS come from OpenTofu (`infra/production/tailscale`,
[external resources](production/external-resources.md#tailscale)); Headscale replaces Tailscale's
service in roadmap step 13. Members reach the LAN Gateway (80, 443), Blocky (53) and their own devices, nothing else.

The router (`apps/tailscale.yaml`, `homelab-router`) has no auth key. After an install (or when its Secret `tailscale`,
which holds its node key, is gone) it prints a login link and waits for it, up to a day:

```sh
kubectl -n tailscale logs deploy/tailscale | grep -m1 https://login.tailscale.com/
```

Open the link signed in as an admin of the tailnet, then approve `homelab-router` under
[Machines](https://login.tailscale.com/admin/machines): device approval is on, and until it is approved the router
passes no traffic, so the LAN apps' names and the Gateway are gone from the tailnet (names outside the domain still
resolve through Mullvad, so it looks half-working). The router advertises `tag:homelab-router`, so it joins as a
tagged device (its key never expires) and the policy approves its two routes by itself. A reinstalled cluster's router
is a new device: remove the old, offline `homelab-router` in the admin console. `just test e2e --env production --focus
TailnetRouter` checks it is approved and running, tagged, and routing both VIPs.

To add a person, [invite them](https://tailscale.com/kb/1371/invite-users), then approve their user and each of their
devices in the admin console (user and device approval are on): a new sign-in adds nothing until an admin approves it.
Phones, Windows and macOS use the router's routes by default; a Linux device needs `sudo tailscale set --accept-routes`
once, or the VIPs stay unreachable.

## Wireguard (requires port-forwarding)

### Prerequisites

Find your public IP address using:

```sh
curl -4 ifconfig.me
```

If you don’t have a static IP address, use dynamic DNS and replace the IP with
your domain name.

Next, configure port forwarding in your router for the WireGuard service.

!!! example

    Each router is different; for example:

    - Protocol: `UDP`
    - Start Port: `51820`
    - End Port: `51820`
    - Local IP Address: `192.168.0.3`, the wireguard VIP (`service_vips.wireguard` in `infra/production/cluster/config.json`; check it with `kubectl get service -n wireguard wireguard`)
    - Start Port Local: `51820`
    - End Port Local: `51820`

The server's key pair comes from OpenTofu (`infra/production/secrets`): its private key reaches the cluster through
OpenBao, and its public key, which every peer needs, is

```sh
scripts/with-secrets terragrunt --working-dir infra/production/secrets output -raw wireguard_public_key
```

The tunnel uses `172.16.0.0/12` (the server is `172.16.0.1`); another private range works, set in
`apps/wireguard.yaml`. Its peers carry placeholder public keys: replace each one with a real device's before use.

### Add a new device to the server

!!! info

    Each device requires its own configuration.

Generate a new key pair for the device. You can generate it for the user, or
they can generate it themselves if they prefer to keep the private key
confidential:

```sh
wg genkey | tee /dev/tty | wg pubkey
```

This will generate a private key and a public key, in that order. The private
key must be saved in a secure password manager, and save the public key for the
next step.

Add the device to the list of peers in `apps/wireguard.yaml`, with its own tunnel address.

!!! example

    A phone's entry:

    ```ini
    [Peer]
    PublicKey = nITHFdgTkNZOTWeSWqnGXjgwlCJMKRCnnUsjMx2yp2U=
    AllowedIPs = 172.16.0.12/32
    ```

    - The public key is the one generated in the previous step.
    - `172.16.0.12/32` is the device's private IP address, manually selected from
      the `172.16.0.0/12` range mentioned above.

### Add the Wireguard config to the device

Create a new configuration file for the device:

```ini
[Interface]
Address = <CLIENT PRIVATE IP>/32
PrivateKey = <CLIENT PRIVATE KEY>

[Peer]
PublicKey = <SERVER PUBLIC KEY>
Endpoint = <SERVER PUBLIC IP>:51820
AllowedIPs = <SERVER PRIVATE IP>/32, <LOAD BALANCER IP RANGE>
```

Replace placeholders with actual values and save as `wg0.conf`.

!!! example

    The same phone's file:

    ```ini
    [Interface]
    Address = 172.16.0.12/32
    PrivateKey = <REDACTED>

    [Peer]
    PublicKey = <the server's public key: the homelab peer in apps/wireguard.yaml>
    Endpoint = <HOME IP>:51820
    AllowedIPs = 172.16.0.1/32, 192.168.0.10/32, 192.168.0.2/32
    ```

Use the `vip` and `service_vips.gateway` of `infra/production/cluster/config.json` in `AllowedIPs`.

The client can now import this configuration and connect to your WireGuard
mesh. Make sure you clean up the `wg0.conf` file after importing it to the
client.

=== "Mobile"

    Generate a QR code from the configuration file:

    ```sh
    qrencode -t ansiutf8 -r wg0.conf
    ```

    Then scan the QR code using the official WireGuard app.

=== "Linux"

    Import the WireGuard configuration using NetworkManager:

    ```sh
    nmcli connection import type wireguard file wg0.conf
    ```

    Activate the connection:

    ```sh
    nmcli connection up wg0
    ```

## Headscale

[Headscale](https://headscale.net) is a self-hosted implementation of the
Tailscale control server that does not require a third-party account. To set it
up, take a look at the changes proposed by [this PR](https://github.com/khuedoan/homelab/pull/190).
