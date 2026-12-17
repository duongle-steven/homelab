# What one app file becomes, rendered the way Argo CD renders it: a workload, its route and its mesh policy
scripts/render-chart apps/excalidraw.yaml dev | grep '^kind:' | sort -u
# expect: kind: AuthorizationPolicy
# expect: kind: HTTPRoute
