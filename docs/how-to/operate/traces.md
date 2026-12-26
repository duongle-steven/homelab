# Traces

Traces are in Tempo (`system/tempo`) for 7 days (1 in the sandbox). Grafana → Explore → data source Tempo.

## What sends spans

| Source | How |
|---|---|
| The Istio Gateways (`gateway`, `public`) | Istio's Telemetry API (`system/istio-system/templates/telemetry.yaml`): every request in the sandbox, a tenth in production |
| Argo CD | `otlp.address` in its params (`system/argocd/values.yaml`) |
| Grafana | `tracing.opentelemetry.otlp` in `grafana.ini` (`platform/grafana/values.yaml`) |

Everything goes to the gateway Collector (`gateway-collector.opentelemetry`, OTLP gRPC 4317 or HTTP 4318), which only
the senders above may call (`allow-otlp` in `system/opentelemetry`: OTLP is never published). A new sender adds its
namespace to `gateway.senders` in `system/opentelemetry/values.yaml`.

Not traced: the ambient mesh's ztunnel makes no spans (L4 only), so calls between services inside the mesh show no
span until waypoints come; Loki, Tempo and Kanidm send none (their own telemetry would mostly trace the telemetry path,
and Kanidm's OTLP is not in kaniop's resources). Apps of our own can get an SDK through the Operator's `Instrumentation`; none does yet.

## From a log line to its trace, and back

The Gateways write a JSON access log line per request with its `trace_id`. In Explore with Loki:

```logql
{k8s_namespace_name="istio-system"} |= "/api/health"
```

Each line's `trace_id` field is a link that opens the trace in Tempo; a trace in Tempo has "Logs for this span", which
queries Loki for its trace id.

A request can carry its own trace id (W3C `traceparent`), to find it later:

```sh
curl -H "traceparent: 00-$(openssl rand -hex 16)-$(openssl rand -hex 8)-01" https://grafana.<domain>/api/health
```

## When Tempo stops deleting (`TempoBlocklistPollFailing`)

Tempo keeps its blocks on its volume (the local backend) and finds them by a poll every 5 minutes that reads each
block's `meta.json`. A node that loses power while Tempo writes a block can leave that block's files empty: the local
backend does not fsync. One empty `meta.json` fails the whole poll (`failed reading unknown blocks: unexpected end of
JSON input` in its log), and then retention and compaction see no block, so nothing is deleted and the volume fills
until `KubePersistentVolumeFillingUp`. `TempoBlocklistPollFailing` fires after half an hour of failed polls.

The image has no shell, so look through a debug container that runs as Tempo's user (uid 10001) and reaches its files
through `/proc/1/root`:

```sh
echo '{"securityContext":{"runAsUser":10001,"runAsGroup":10001,"runAsNonRoot":true,"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]},"seccompProfile":{"type":"RuntimeDefault"}}}' > debug.json
kubectl -n tempo debug tempo-0 --image=docker.io/library/busybox:1.38.0 --target=tempo --profile=restricted \
  --custom=debug.json --container=inspect -- sleep 1800
kubectl -n tempo exec tempo-0 -c inspect -- sh -c \
  'cd /proc/1/root/var/tempo/traces/single-tenant && find . -name meta.json -size 0'
```

Move each block whose files are empty out of the tenant's directory (its data was never written, so nothing is lost):

```sh
kubectl -n tempo exec tempo-0 -c inspect -- sh -c \
  'cd /proc/1/root/var/tempo && mkdir -p corrupt-blocks && mv traces/single-tenant/<block> corrupt-blocks/'
```

The next poll logs `writing tenant index` with the number of blocks it found, and retention starts deleting the
blocks older than 7 days. Delete `corrupt-blocks` once the poll is back. The debug container stops after its
`sleep`; it stays listed on the pod until the pod is replaced.
