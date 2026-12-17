# Kiali

## What it is for

Kiali (`system/kiali`) draws the mesh from Prometheus and checks Istio's configuration: who talks to whom, how much,
and whether the AuthorizationPolicies and routes are valid. It changes nothing: a change to the mesh goes through
git.

It is at `https://kiali.<domain>/kiali`, on the LAN Gateway only (the sandbox:
`https://kiali.127-0-0-1.nip.io/kiali`). Sign in with Kanidm.

## Who may do what

Only `homelab-admins`: Kanidm gives no other group a scope for the client `kiali`. Kiali is read-only for them too:
its service account can only read (the API server refuses a write), and `view_only_mode` hides the UI's write
actions. The rights of every tool side by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### Read the graph

1. **Traffic Graph**, then choose the namespaces at the top (for example `forgejo` and `istio-system`).
2. Pick a time range and **Display → Traffic Distribution** or **Traffic Rate** for the edges' labels.
3. Inside the mesh the edges carry TCP only: connections and bytes between workloads. The edges from the Gateways
   (`gateway-istio`, `public-istio`) carry HTTP: request rates, response codes and latency. L7 inside the mesh needs
   waypoints, which the homelab has none of yet.

### Find a call an AuthorizationPolicy refused

1. **Traffic Graph** for the caller's and the callee's namespaces: an edge with failed TCP connections points to a
   refusal.
2. **Istio Config**, filtered by the callee's namespace, lists its `AuthorizationPolicy` `allow`; open it to read the
   callers it names, and any validation warning Kiali raises.
3. To confirm, read ztunnel's log in Grafana, which names both ends of a refused connection:
   `{k8s_namespace_name="istio-system", k8s_container_name="istio-proxy"} |= "policy rejection"`.
4. Add the caller to the callee's `allow` in git ([Network and mesh](../explanation/network-and-mesh.md)).

### Check Istio's configuration

**Istio Config** lists the mesh's objects per namespace (AuthorizationPolicies, Gateway API routes, PeerAuthentications)
with Kiali's validation: a red or yellow mark names the problem, for example a route to a Service that does not
exist.

## When it breaks

- **The graph is empty:** pick a longer time range; then check that Prometheus scrapes ztunnel and the Gateways
  (`system/istio-system`'s PodMonitors) in Grafana.
- **No HTTP edges inside the mesh:** expected; only the Gateways see HTTP.
- **Access Denied at sign-in:** you are not in `homelab-admins`.

Traces are not in Kiali (its tracing is off): read them in [Grafana](grafana.md#open-a-trace-from-the-gateway-editors-and-admins).

## More

- [Kiali's documentation](https://kiali.io/docs/)
- Why it is read-only: [Kiali, read-only](../reference/decisions/kiali-read-only.md)
