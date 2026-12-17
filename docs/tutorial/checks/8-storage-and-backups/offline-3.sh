# The hourly local snapshots, a CronJob beside Velero
grep -E '^  name:|schedule:' system/velero/templates/snapshots.yaml
# expect: name: snapshots
# expect: schedule: "0 * * * *"
