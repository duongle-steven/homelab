# 7. Observability

## What this layer does

What the homelab measures, logs and traces, and how a problem reaches a person.

- **Metrics:** Prometheus (`system/monitoring-system`, kube-prometheus-stack) scrapes the cluster, the nodes and the
  components; every component's alerts are `PrometheusRule`s beside it.
- **Logs:** the OpenTelemetry Collector (`system/opentelemetry`) runs an agent on every node, reading every pod's log
  and the API server's audit log, and a gateway for Kubernetes events and traces. Loki (`system/loki`) keeps them, 30
  days in production, and its ruler alerts on log lines.
- **Traces:** Tempo (`system/tempo`) keeps the traces the Istio Gateways start; Grafana opens a trace from its access
  log line.
- **Grafana** (`platform/grafana`) reads all three; **Kiali** draws the mesh from Prometheus, read-only.
- **Alerts reach a person** through Alertmanager, by ntfy to a phone and by Telegram as a second path; below
  `critical`, alerts wait out the night.

It needs chapter 3's mesh (every scrape and push crosses it, each allowed by name) and chapter 5's Kanidm (Grafana and
Kiali sign in through it). Every later chapter's components bring their own rules and dashboards.

## Where it lives

1. `system/monitoring-system/values.yaml`: Prometheus, Alertmanager and its routes (ntfy, Telegram, the night).
2. A component's alerts: `system/velero/templates/prometheus-rule.yaml`, or any `templates/*-rule.yaml`.
3. `system/opentelemetry/templates/`: `agent.yaml` and `gateway.yaml`.
4. `system/loki/values.yaml` (the retention and the ruler) and `system/loki/templates/audit-rules.yaml` (the log
   alerts).
5. `docs/reference/generated/alerts.md`: every alert of the homelab's own, generated from the rules.

## See it run

```sh
just dev --tests 'monitoring || logs'
```

This chapter needs more than the core: the groups `metrics` and `observability`, about 6.3Gi of the sandbox's 8Gi.
Grafana is at <https://grafana.127-0-0-1.nip.io> ([Grafana](../tools/grafana.md)). The trace specs
(`just dev --tests 'traces'`) also read Backstage's spans, so that run builds `backstage` and what it needs (`ci`,
`git`), about 7.4Gi.

## Check yourself

??? question "Why do logs and traces go through the OpenTelemetry Collector?"

    One collector, on the OpenTelemetry standard, for logs and traces: an agent per node for the pods' and the audit
    logs, a gateway for the cluster's events and the traces. See [Loki and Tempo through the OpenTelemetry Collector](../reference/decisions/logs-and-traces.md).

??? question "Why are the API server's and OpenBao's audit logs in Loki, beside the other logs?"

    One place to search and one ruler to alert from, kept longer than the other logs. See
    [The API server's and OpenBao's audit logs in Loki](../reference/decisions/audit-logs-in-loki.md).

??? question "Why is Kiali read-only?"

    A change to the mesh goes through git like any other; a UI that could write would be a second, unreviewed path.
    See [Kiali, read-only](../reference/decisions/kiali-read-only.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/7-observability/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/7-observability/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/7-observability/offline-3.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/7-observability/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/7-observability/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/7-observability/sandbox-3.sh"
```

## Next

[8. Storage and backups](8-storage-and-backups.md): where the data lives and how it comes back. The whole picture of this chapter is
[Observability](../explanation/observability.md); the steps are in [Alerts](../how-to/operate/alerts.md),
[Logs](../how-to/operate/logs.md) and [Traces](../how-to/operate/traces.md).
