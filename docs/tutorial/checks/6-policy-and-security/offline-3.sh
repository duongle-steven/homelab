# The same policies on the renders, before merge: the controllers are judged here, the pods at admission
TARGETS=apps/excalidraw.yaml scripts/check-policy
# expect: every workload passes
