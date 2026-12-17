# What one app file becomes: its workload, route, Kanidm client admitting only its access group, and a claim's backup label
scripts/render-chart apps/actualbudget.yaml dev | grep -E '^kind: (Deployment|HTTPRoute|KanidmOAuth2Client|PersistentVolumeClaim)|group: homelab-budget|homelab/backup:' | sort -u
# expect: kind: KanidmOAuth2Client
# expect: group: homelab-budget
# expect: homelab/backup: manual
