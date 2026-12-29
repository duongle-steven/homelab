#!/bin/sh
# The football-club app's host label on the cluster's Argo CD cluster Secret (annotation footballHost), empty when there
# is none yet. A cluster that cannot be asked fails: read as empty, the site would move to another address. Env: KUBECONFIG
set -eu
secret=$(kubectl -n argocd get secret in-cluster --ignore-not-found -o json)
[ -n "$secret" ] || exit 0
printf '%s' "$secret" | jq -r '.metadata.annotations.footballHost // ""'
