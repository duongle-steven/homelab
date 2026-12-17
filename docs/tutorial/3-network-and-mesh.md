# 3. Network and mesh

## What this layer does

How a request reaches an app, and what may talk to what. Four pieces, each denying by default:

- **The Gateways** (Gateway API, served by Istio): `istio-system/gateway` on the LAN, `istio-system/public` for the
  few public apps behind the Cloudflare Tunnel. An app publishes an `HTTPRoute` on one of them; there are no
  `Ingress` objects.
- **The ambient mesh**: every namespace Argo CD manages joins it, and ztunnel on each node carries the traffic between
  pods with mutual TLS. No sidecars.
- **Default-deny ingress**: `deny-all`, an `AuthorizationPolicy` with no rules in `istio-system`, refuses every call in
  the mesh; each namespace then allows its own callers with an `AuthorizationPolicy` `allow` (itself, its Gateway on
  the route's port, Prometheus on its metrics, named callers).
- **Default-deny egress**: `system/egress` renders NetworkPolicies into every namespace, letting pods reach the
  cluster, the API server and the Gateway; the internet only for the namespaces listed in its values.

It needs chapter 2's Argo CD (every piece is an Application) and gives every later chapter its addresses and its
walls: a new component that calls another needs a line in an `allow`, and one that calls the internet a line in
`system/egress/values.yaml`.

## Where it lives

1. `system/istio-system/`: `templates/gateway.yaml` (the Gateways), `templates/deny-all.yaml`, and `values.yaml`'s
   `public:` (the apps the public Gateway admits) and the mesh's settings.
2. An app's `allow`: rendered from `apps/excalidraw.yaml` (`rawResources`), or a chart's
   `templates/authorization-policy.yaml`.
3. `system/egress/values.yaml`: which namespaces reach the internet, on which ports.
4. `scripts/check-mesh-policies`: the basic check that every component has its `allow`, opens HBONE (15008) in its
   own NetworkPolicies and keeps webhooks outside the mesh.

## See it run

```sh
just dev --tests 'egress || (gateway && !forgejo && !zot && !public)'
```

Open <https://draw.127-0-0-1.nip.io>: your browser reaches the localhost proxy, the Gateway, then the app through the
mesh. The graph of who calls whom is in Kiali ([Kiali](../tools/kiali.md)), which comes with the group `observability`:
`just dev --tests 'kiali'`.

What a refused call looks like is the spec `MeshRejectsPlaintext` (`test/e2e/mesh_test.go`): it starts a pod outside
the mesh and one inside it that no `allow` names, both calling excalidraw, sees both refused, and finds ztunnel's
`policy rejection` in its log. It creates pods, so it is named here rather than copied as a command:
`just dev --tests 'mesh'` runs it (with the group `metrics`).

## Check yourself

??? question "Why does Istio serve the Gateways, rather than a separate ingress controller?"

    The mesh is Istio already, so one control plane serves both, and the Gateway API is the standard both speak.
    See [Gateway API on Istio](../reference/decisions/gateway-api-on-istio.md).

??? question "Why the ambient mesh instead of sidecars?"

    ztunnel gives every pod mutual TLS and identity without a sidecar per pod: less memory on small nodes, no pod
    restart to join. See [Istio ambient mesh](../reference/decisions/istio-ambient-mesh.md).

??? question "Why deny by default both ways?"

    A compromised pod reaches only what its namespace's policies name, inside the cluster and out of it; an allow
    is written next to the component that needs it, and a check fails a component without one. See
    [Default deny](../reference/decisions/default-deny.md).

Without a cluster (rendering fetches the charts once):

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/offline-3.sh"
```

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/offline-4.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/sandbox-3.sh"
```

```sh
--8<-- "docs/tutorial/checks/3-network-and-mesh/sandbox-4.sh"
```

## Next

The next chapters (secrets, identity, policy) come with the tutorial's second part; until then, the whole picture of
this one is [Network and mesh](../explanation/network-and-mesh.md), with the addresses and flows in
[Networking](../reference/architecture/networking.md).
