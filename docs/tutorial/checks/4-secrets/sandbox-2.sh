# The namespace's store: OpenBao's role apps, reading secret/argocd/ only
kubectl -n argocd get secretstore openbao
# expect: True
