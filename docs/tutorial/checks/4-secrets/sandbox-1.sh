# OpenBao, unsealed by itself with the key OpenTofu made: its readiness probe is `bao status`, which fails while sealed
kubectl -n openbao get pod openbao-0 -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}'
# expect: True
