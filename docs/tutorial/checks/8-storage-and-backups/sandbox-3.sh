# Every claim with its backup label
kubectl get pvc -A -L homelab/backup
# expect: BACKUP
# expect: daily
