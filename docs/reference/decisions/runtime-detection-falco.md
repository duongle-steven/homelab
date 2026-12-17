# Falco detects at runtime and alerts; it responds to nothing

Falco watches every node's system calls with its stable rules and alerts through Loki and Alertmanager; nothing is
killed or blocked automatically. Replaces: no runtime detection.

## Context

Admission policies judge what is deployed, not what a container does once it runs: a shell spawned in a web server, a
crypto miner pulled by a compromised image, a read of a sensitive file. Automatic response on a false positive could
take down a household app.

## Decision

- Falco (`system/falco`) with the modern eBPF driver, the image's stable rules plus one vendored miner rule (no
  download at start), events from `warning` up as JSON into Loki.
- Loki's ruler alerts `FalcoCriticalEvent` and `FalcoErrorEvent`; Prometheus alerts when Falco is not running,
  stalled or dropping events.
- An accepted event is a Falco exception with a reason in its values; the sandbox's full suite runs with a clean
  baseline.
- A response tool (Falco Talon) only later, for a short list of near-certain rules, after production's numbers.

## Alternatives considered

- **Tetragon:** can enforce in the kernel, but tied to Cilium's ecosystem and its policies are lower level.
- **Response from day one:** a false positive would kill a running app.
- **Nothing at runtime:** leaves admission as the only control.

## Consequences

- An alert needs a person to look; the dashboard "Security" shows Falco's events beside the audit logs.
- In the sandbox Falco shares WSL's kernel, so it also sees the workstation's processes (accepted separately).
- Its probe costs CPU on every node; its resources are set from production's numbers.

## What would change it

Production's events showing rules precise enough for automatic response.

## Sources

- [Runtime detection](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-10-runtime-detection-design.md)
