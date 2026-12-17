# Velero's daily schedule and the hourly snapshots' CronJob
kubectl -n velero get schedules.velero.io,cronjobs
# expect: daily
# expect: snapshots
