# Loki, Tempo and the OpenTelemetry Collector for logs and traces

Logs go to Loki and traces to Tempo, both collected by OpenTelemetry Collectors that the OpenTelemetry Operator runs;
metrics stay with Prometheus. Replaces: loki-stack with Promtail, then Grafana Alloy.

## Context

loki-stack and Promtail were deprecated. Logs from every pod and Kubernetes' events needed a collector; traces from the
Gateways and the tools needed somewhere to go. One collector for both, on an open standard, is less to run.

## Decision

- Loki 3 as a single binary (`system/loki`), 30 days for logs and 60 for the audit streams; its ruler alerts through
  Alertmanager.
- The OpenTelemetry Operator (`system/opentelemetry`) runs a collector on every node reading `/var/log/pods`, and a
  gateway collector that receives traces and watches Kubernetes' events once for the cluster.
- Tempo (`system/tempo`) keeps traces; the Gateways sample a tenth of requests in production, every one in the sandbox.
- Grafana reads Prometheus, Loki and Tempo, with links between them.

## Alternatives considered

- **Grafana Alloy:** worked (it replaced Promtail first), but it is one vendor's collector; the OpenTelemetry Collector
  is the standard the apps' own instrumentation speaks.
- **Elasticsearch or OpenSearch:** heavier, for full-text search the homelab does not need.
- **Loki in microservices mode:** for volumes far beyond three nodes.

## Consequences

- One collector configuration for logs and traces, in the OpenTelemetry standard.
- Traces exist only where something makes spans: the Gateways and instrumented tools; inside the ambient mesh there are
  none until waypoints.
- Loki's volume is fixed in size, so retention is measured in production and shortened rather than the volume raised.

## What would change it

Log volume beyond a single Loki, or apps of our own that need traces inside the mesh.

## Sources

- [Logs](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-17-logs-design.md)
- [OpenTelemetry](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-11-14-opentelemetry-design.md)
