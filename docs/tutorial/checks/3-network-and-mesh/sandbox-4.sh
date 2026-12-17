# The route that publishes the app, attached to the LAN Gateway
kubectl -n excalidraw get httproute -o jsonpath='{range .items[*]}{.spec.hostnames} {.spec.parentRefs[0].name}{"\n"}{end}'
# expect: draw.
# expect: gateway
