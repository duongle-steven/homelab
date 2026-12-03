# The testbed pulls through the sandbox's registry caches

**Status:** approved *(user, 2026-12-03)*, implemented with the deferred-minors triage.

## Why

12a-2 chose no image cache for the testbed *(user: few deploys, and closer to a real deploy)*, to be added "only if a
measurement shows pulls dominate". On 2026-11-27 a slow quay.io timed out Ceph's 1.5 GB image and failed G11's
proof (`TestbedSynced`, `TestbedCeph`): an outside service failed what the testbed exists to measure. Direct pulls are
proven elsewhere now: GitHub Actions' sandbox runs with no cache (`HOMELAB_SANDBOX_CACHE=0`) on every pull request
that asks for it, the testbed pulled directly through every run since 12a-2, and production's first deploy pulls
directly as before. The testbed's value is several nodes, Ceph, the VIPs and power cuts, which a cache does not touch
*(user, 2026-12-03: reverses 12a-2's no-cache)*.

## What

- **The caches stay the sandbox's** (`infra/_modules/k3d`: `homelab-cache-*`, registry:3 pull-through, a week's
  expiry, on the k3d network, each with an address the k3d module pins), so one set serves both and outlives either. They run while the
  sandbox is stopped (`just dev-stop` stops the cluster, not the registries); the testbed never runs beside the
  sandbox, but its caches are a few tens of MB each.
- **A forwarder on the bridge** (`infra/_modules/testbed-vms`, container `homelab-testbed-cache-proxy`, host network,
  `alpine/socat` as the sandbox's localhost proxy): the VMs reach the workstation only on the libvirt bridge's address
  (`network.gateway`, 192.168.100.1), and WSL reaches no port Docker publishes (the first version forwarded to the
  caches' `127.0.0.1` ports and every request hung). It listens on the bridge's address on each mirror's port and
  forwards to the cache's own address on the k3d network (port 5000), which the k3d module pins; the addresses are read
  again at every `just testbed`.
- **The nodes' mirrors** come from `config.json`'s `registry_mirrors` (registry → endpoint), the testbed's only:
  production's has none, so its nodes and its first deploy pull directly. The node flake writes them to
  `/etc/rancher/k3s/registries.yaml`, and k3s restarts when it changes (`lab cluster upgrade` drains first).
- **Fallback:** containerd tries a mirror, then the registry itself, so a missing cache (no sandbox ever built, a
  cache removed) or a stopped forwarder costs a refused connection, never a failed pull.

## Not done

- No warm-up for the testbed: a pull-through cache fills on the first pull, and the sandbox's `warm-image-cache`
  already fills most images both run.
- Production never mirrors: its nodes are not on the workstation's bridge, and its pulls are what the first deploy
  proves.

## Proof

Offline: the node flake renders the mirrors for the testbed and none for production (`TestMetalRegistryMirrors`), the
testbed's mirror ports are the k3d module's cache ports (`TestTestbedMirrorsAreTheCaches`). On the testbed:
`just testbed`, then the cache's own log shows the nodes' pulls (`docker logs k3d-homelab-cache-quay-io`).
