# An ExternalSecret turning OpenBao's value into the Secret Argo CD reads (its status only: the tutorial never prints a value)
kubectl -n argocd get externalsecret argocd-backstage-account
# expect: SecretSynced
