# Grafana

## What it is for

Grafana shows the homelab's metrics (Prometheus), logs (Loki) and traces (Tempo) in one place: dashboards for the
cluster, the nodes and each component, **Explore** for questions no dashboard answers, and the alert list. How the
three fit together: [Observability](../explanation/observability.md).

It is at `https://grafana.<domain>` (the sandbox: `https://grafana.127-0-0-1.nip.io`). Choose **Sign in with
Kanidm**. The local `admin` account is for when Kanidm is down; its password is OpenBao's
`secret/grafana/generated/admin` (`password`), read with [the admin role](openbao.md#read-a-value).

## Who may do what

- `homelab-admins`: Grafana Admin, every setting, user and data source.
- `homelab-editors`: Editor, edit dashboards and use Explore.
- `homelab-users`: Viewer, read dashboards.

Dashboards that matter come from git (ConfigMaps labelled `grafana_dashboard` in `monitoring-system`, such as
**Security** and **Blocky**): an edit made in the UI to one of them is lost when Grafana restarts. Change its file in
the repository instead. The rights of every tool side by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### Find a pod's logs in Loki (editors and admins)

1. **Explore**, data source **Loki**.
2. Switch to **Code** and query by namespace and container, for example
   `{k8s_namespace_name="forgejo", k8s_container_name="forgejo"} |= "error"`.
3. Set the time range at the top; **Live** follows new lines.

More queries (events, one app, the node): [Logs](../how-to/operate/logs.md).

### Open a trace from the Gateway (editors and admins)

1. **Explore**, data source **Loki**, query the Gateways' access log:
   `{k8s_namespace_name="istio-system"} |= "/api/health"`.
2. Expand a line: its `trace_id` field is a link that opens the trace in Tempo.
3. From a span in Tempo, **Logs for this span** goes back to Loki.

What sends spans, and how to send a request with your own trace id: [Traces](../how-to/operate/traces.md).

### Read a metric (editors and admins)

1. **Explore**, data source **Prometheus**.
2. Use the **Metrics browser**, or type a query such as
   `sum by (namespace) (container_memory_working_set_bytes{container!=""})`.
3. **Add to dashboard** keeps it (editors and admins), in a dashboard of your own.

### See what is firing

**Alerting → Alert rules** lists every rule and its state. Notifications go to ntfy and Telegram:
[Alerts](../how-to/operate/alerts.md).

## When it breaks

- **A panel shows "No data":** check the time range first, then the data source (Prometheus keeps 10 days, Loki 30,
  Tempo 7).
- **Loki or Tempo answers with an error:** see whether their pods run in `loki` and `tempo` (Argo CD, or
  `kubectl -n loki get pods`).
- **A dashboard edit vanished:** the dashboard comes from git (above).
- **Sign-in fails:** check Kanidm and your group; the local `admin` still works.

## More

- [Grafana's documentation](https://grafana.com/docs/grafana/latest/)
- [LogQL](https://grafana.com/docs/loki/latest/query/) and [TraceQL](https://grafana.com/docs/tempo/latest/traceql/)
