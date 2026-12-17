# The LAN Gateway, served by Istio, programmed and given an address
kubectl -n istio-system get gateway gateway -o jsonpath='{.status.conditions[?(@.type=="Programmed")].status} {.status.addresses[0].value}'
# expect: True
