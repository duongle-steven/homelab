# Gateway API, served by Istio, with no Ingress objects

Routes are Gateway API `HTTPRoute`s (and a `TCPRoute` for Forgejo's SSH) on two Istio Gateways: `gateway` for the
LAN and `public` for the internet. Replaces: ingress-nginx and `Ingress` objects, then Cilium's Gateway.

## Context

ingress-nginx's `Ingress` needs controller-specific annotations for anything beyond host and path, and is being
retired. Gateway API is the successor, with roles (who owns the Gateway, who attaches a route) the homelab uses: the
platform owns two Gateways, each app attaches its routes.

## Decision

- Two Gateways in `system/istio-system`: `gateway` (LAN, at kube-vip's address) and `public` (reached only through
  the Cloudflare Tunnel, [public path](public-path-through-cloudflare.md)).
- Istio implements them, so the Gateways are part of the mesh and its telemetry.
- Gateway API's CRDs come from its latest release's `standard-install.yaml` through k3s's auto-deploy manifests,
  pinned in the nodes' flake (`k3s-server.nix`) and the sandbox's k3d module; k3s's packaged copy is disabled.
- `scripts/render-chart` renders Gateway API kinds as `v1`, as Argo CD does.

## Alternatives considered

- **ingress-nginx:** retiring, annotation-driven, and a second proxy beside the mesh.
- **Cilium's Gateway:** went with Cilium ([k3s's networking](k3s-networking-defaults.md)).
- **Envoy Gateway or Traefik:** another proxy and controller beside Istio, which serves Gateways anyway.

## Consequences

- An app chooses its exposure by its route's `parentRefs`; `global.publicGateway` names `public` in production
  and `gateway` in the sandbox.
- Gateway `public` admits routes only from the namespaces listed under `public` in
  `system/istio-system/values.yaml`.

## What would change it

Gateway API features Istio lags on that an app needs, or leaving Istio.

## Sources

- [Gateway API](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-13-gateway-api-design.md)
- [k3d and Istio](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-14-k3d-istio-design.md)
- Upstream's decision records (khuedoan/homelab)
