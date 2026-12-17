# What OpenTofu told Argo CD: the repository, the revision and the backup endpoint, as the cluster Secret's annotations
kubectl -n argocd get secret in-cluster -o jsonpath='{.metadata.annotations}'
# expect: "repository"
# expect: "revision"
