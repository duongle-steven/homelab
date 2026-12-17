# Every Application Argo CD keeps equal to git, with its sync and health
kubectl -n argocd get applications
# expect: SYNC STATUS
# expect: excalidraw
