# Egress denied by default in every namespace system/egress renders into, then opened for the cluster and the API server
scripts/render-chart system/egress dev | grep -E '^  name: '
# expect: name: deny-all-egress
# expect: name: allow-kube-api
