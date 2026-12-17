# Observability

What the homelab measures, logs and traces, and how a problem reaches a person. The steps are in
[Alerts](../how-to/operate/alerts.md), [Logs](../how-to/operate/logs.md), [Traces](../how-to/operate/traces.md) and
[Kiali](../how-to/operate/kiali.md). Who did what (the audit logs) is in
[Policy and security](policy-and-security.md#who-did-what).

## Metrics

Prometheus (`system/monitoring-system`, kube-prometheus-stack) scrapes the cluster, the nodes and the components'
own metrics. Production runs two replicas on different nodes, each scraping everything, so the loss of one node still
leaves the alerts evaluated. Each replica keeps 10 days, capped below its volume's size. Grafana reads Prometheus, Loki
and Tempo, with links between them.

## Logs

The OpenTelemetry Operator (`system/opentelemetry`) runs two collectors:

- an agent on every node, which reads every pod's log under `/var/log/pods` and the API server's audit log;
- a gateway collector, which watches the cluster's Kubernetes events once and receives traces.

The agent remembers where it stopped and queues on the node what Loki has not yet taken, so a Loki outage plus an
agent restart loses no line. Loki (`system/loki`) runs as a single binary and keeps 30 days of logs and 60 of the
audit streams. Its ruler evaluates log-based alerts and sends them through Alertmanager like the others. Logs are never
backed up: they are useful for weeks, not years.

## Traces

Tempo (`system/tempo`) keeps traces for 7 days. The Istio Gateways start them: every request in the sandbox, a tenth in
production. Argo CD and Grafana send their own spans. A Gateway's access log line carries its trace id, so Grafana opens
the trace from the log line and the log lines from the trace. Inside the mesh there are no spans: ztunnel works at L4,
and L7 inside the mesh needs waypoints, which come only when an app of our own needs them.
Why: [Loki and Tempo through the OpenTelemetry Collector](../reference/decisions/logs-and-traces.md).

## The mesh's graph

Kiali (`system/kiali`) draws the mesh from Prometheus (ztunnel's TCP metrics, and L7 at the Gateways) and checks
Istio's configuration. It is read-only: its service account can only read, and its UI's write actions are hidden.
Only `homelab-admins` sign in, and only on the LAN. A change to the mesh goes through git like any other.
Why: [Kiali, read-only](../reference/decisions/kiali-read-only.md).

## How an alert reaches a person

One person is on call around the clock. Alertmanager (three replicas in production, one per node) sends every alert
by two paths:

- **ntfy**, in the cluster, to a phone. Its notifications follow the alert's severity, and critical alerts ring
  through Do Not Disturb.
- **Telegram**, as a second path for while ntfy is down.

Between 23:45 and 08:45, alerts below `critical` wait until morning. Critical alerts, the security alerts and the
heartbeat never wait.

The heartbeat is the `Watchdog` alert, which always fires. Each one pushes back a message scheduled in ntfy, so ntfy
sends that message when Prometheus or Alertmanager stops. Nothing inside the cluster can report that the whole
cluster, ntfy or the Tunnel is down; that needs a dead man's switch outside it, still an idea.
