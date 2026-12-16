#!/bin/sh
# Mirror the off-site R2 backup bucket into the locked B2 bucket. rclone sync hides (never hard-deletes) a blob gone
# from R2 on B2, because the key lacks deleteFiles and --b2-hard-delete is not set; the bucket's compliance lock and
# lifecycle enforce retention. Recovery is rclone copy with version_at (docs/how-to/operate/backup-and-restore.md).
set -eu
exec rclone sync "r2:${SOURCE}" "b2:${DESTINATION}" \
  --config "${RCLONE_CONFIG}" --cache-dir /tmp --checksum --fast-list --stats-one-line --log-level INFO
