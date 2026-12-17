# The two collectors: an agent on every node, a gateway for events and traces
kubectl -n opentelemetry get opentelemetrycollectors
# expect: agent
# expect: gateway
