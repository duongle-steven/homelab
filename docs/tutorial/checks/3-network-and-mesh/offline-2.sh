# What an app lets in: its own namespace, its Gateway on the route's port, Prometheus on its metrics
scripts/render-chart apps/excalidraw.yaml dev | grep -A30 '^kind: AuthorizationPolicy' | grep -E 'name: allow|namespaces:|principals:|- excalidraw|istio-system'
# expect: name: allow
# expect: - excalidraw
