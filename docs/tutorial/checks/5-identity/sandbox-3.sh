# The Secret kaniop wrote the client's secret into, where Argo CD reads it (its name only, never its data)
kubectl -n argocd get secret argocd-kanidm-oauth2-credentials -o name
# expect: secret/argocd-kanidm-oauth2-credentials
