# The daily off-site backup: volumes only, those labelled daily, paused until a person enables backups on a new cluster
grep -E 'kind: Schedule|paused:|includedResources|homelab/backup' system/velero/templates/schedule.yaml
# expect: paused: true
# expect: homelab/backup: daily
