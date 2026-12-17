# An app file rendered the way Argo CD renders it, for the sandbox: the kinds of what it deploys
scripts/render-chart apps/excalidraw.yaml dev | grep '^kind:' | sort -u
# expect: kind: Deployment
# expect: kind: HTTPRoute
