# Example for a staging (docs/how-to/install/staging.md): production's unit with production renamed staging. Never run.
# staging: its own buckets (resource_prefix). R2's free tier is per account; on production's account the staging's
# backups count against it.
include "root" {
  path = find_in_parent_folders("root.hcl")
}

# The R2 bucket for off-site backups, its write-only token and Kopia's password (docs/how-to/operate/backup-and-restore.md)
terraform {
  source = "${find_in_parent_folders("_modules")}//backup"
}

inputs = {
  resource_prefix = "homelab-staging"
}
