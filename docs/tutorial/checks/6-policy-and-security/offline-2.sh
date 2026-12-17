# An exception lives beside its workload, with its reason, a sync wave before the workload it excuses
scripts/render-chart apps/excalidraw.yaml dev | grep -A10 '^kind: PolicyException' | grep -E 'name:|sync-wave|homelab/reason'
# expect: name: pod-security
# expect: homelab/reason:
