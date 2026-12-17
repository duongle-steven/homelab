# Every volume claim says how it is backed up (daily, manual or none), and the check holds the list
scripts/check-backup-groups | tail -3
# expect: check-backup-groups: 0 failures
