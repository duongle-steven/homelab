# No UPS: every outage is a cut, and the cluster recovers by itself

There is no UPS, so a power outage cuts every node at once; the BIOS restores the last state, and the cluster recovers
with no person, its acknowledged writes intact. A planned stop is `lab cluster shutdown`. Replaces: nothing.

## Context

A home loses power now and then. A UPS adds cost, a battery to replace and its own failure modes; without one,
correctness has to come from the software and the disks.

## Decision

- BIOS "Restore on AC power loss" is Last State; Wake-on-LAN boots the normal order.
- `lab cluster shutdown` marks the shutdown, stops Argo CD's controller, suspends CronJobs, waits for Jobs, sets
  Ceph's `noout` and powers every node off at once; the unit `cluster-startup` undoes it by itself once most nodes are
  back.
- Recovery is proven with data on the sandbox's node power-cut spec and the testbed's VMs destroyed at once, and
  without data on production's nodes cut with the router.
- A UPS is its own step when one is bought (line-interactive, pure sine wave, NUT with `shutdown.return`).

## Alternatives considered

- **A UPS now:** cost and upkeep before the software's recovery was even measured.
- **Graceful shutdown only:** impossible without a UPS to warn of the cut.

## Consequences

- A cut with data in flight relies on the disks keeping what they acknowledged.
- After a cut, services return in minutes, not seconds.

## What would change it

Buying a UPS, or a disk that loses acknowledged writes in a cut.

## Sources

- [Power cut (sandbox)](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-25-power-cut-design.md)
- [Power](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-04-power-design.md)
