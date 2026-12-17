# Every alert of the homelab's own, generated from the rules: two of them, with their environments and severity
grep -E '^\| (VeleroNoRecentBackup|SecretRotationFailed) ' docs/reference/generated/alerts.md | cut -d'|' -f2-4
# expect: VeleroNoRecentBackup
# expect: SecretRotationFailed
