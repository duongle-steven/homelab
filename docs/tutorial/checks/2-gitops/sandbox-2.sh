# The Application the apps ApplicationSet made from apps/excalidraw.yaml: app-template with that file as its values
kubectl -n argocd get application excalidraw -o jsonpath='{.spec.sources[*].chart} {.spec.sources[*].helm.valueFiles}'
# expect: app-template
# expect: apps/excalidraw.yaml
