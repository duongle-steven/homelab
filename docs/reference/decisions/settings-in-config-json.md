# Where the homelab runs lives only in config.json

The domain, time zone, seed repository, addresses and every other setting that depends on where the homelab runs are in
`infra/<env>/cluster/config.json`, and nowhere else. Replaces: addresses and the domain written in charts and app
files.

## Context

The same charts run in the sandbox, the testbed and production, and a fork runs them on another network and domain.
Any address or domain written in a chart has to be found and changed in each place, and a missed one fails late.

## Decision

- Each environment has one `config.json` (upstream's `nixos` format plus `service_vips`), read by the nodes'
  flake, OpenTofu and Argo CD.
- Argo CD's ApplicationSets read it through a git files generator and pass it to every chart and app as
  `global.baseDomain`, `global.timezone`, `global.seedRepository` and `global.addresses.*`;
  `scripts/env-values` does the same offline, for the checks.
- Charts and app files hold no address or domain. A subchart that does not template one gets it from a wrapper
  template. `scripts/check-env-config` fails otherwise.

## Alternatives considered

- **Values files per environment** holding addresses: the same value in many files.
- **Settings in OpenTofu only**, passed into the cluster Secret: fine for what is known only at apply time, but the
  nodes, the offline checks and a reader also need these, and they are plain data in git.

## Consequences

- A fork changes one file per environment for its network and domain.
- The globals avoid `domain` and `network`, which argo-cd's and Istio's charts already use.
- One setting stays outside: Renovate's time zone (its chart does not template it).

## What would change it

An environment whose settings cannot be public or private-LAN data in git, which would move them to OpenTofu's kept
values and the cluster Secret.

## Sources

- [Network config](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-15-network-config-design.md)
- [Environment settings](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-16-env-settings-design.md)
