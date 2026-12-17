# Argo CD synced the sample app every core run deploys
kubectl -n argocd get application excalidraw -o jsonpath='{.status.sync.status} {.status.health.status}'
# expect: Synced Healthy
