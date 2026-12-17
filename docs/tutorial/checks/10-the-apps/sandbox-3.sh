# The app's volume with its backup label: manual, off-site only by lab backup push
kubectl -n actualbudget get pvc -L homelab/backup
# expect: manual
