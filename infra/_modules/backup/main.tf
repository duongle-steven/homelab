# Off-site backups (upstream nixos's module): the R2 bucket Velero writes to, a token that can write only that bucket,
# and Kopia's repository password. All three outlive the cluster (prevent_destroy): the password must never exist only
# in OpenBao, which is itself in the backups. Their secrets are the output `secrets`; infra/<env>/secrets writes them
# into OpenBao (docs/how-to/operate/backup-and-restore.md).

# The account the token belongs to: no account id in the repository
data "cloudflare_accounts" "this" {
  lifecycle {
    postcondition {
      condition     = length(self.result) == 1
      error_message = "The Cloudflare token must see exactly one account (scope it to yours)."
    }
  }
}

locals {
  account_id = data.cloudflare_accounts.this.result[0].id
}

data "cloudflare_account_api_token_permission_groups_list" "backup" {
  account_id = local.account_id

  # Cloudflare renaming the group would otherwise create a token without it
  lifecycle {
    postcondition {
      condition     = length([for group in self.result : group if group.name == "Workers R2 Storage Bucket Item Write"]) == 1
      error_message = "Cloudflare's permission group \"Workers R2 Storage Bucket Item Write\" was not found."
    }
  }
}

resource "random_password" "repository" {
  length = 32

  lifecycle {
    prevent_destroy = true
  }
}

resource "cloudflare_r2_bucket" "backup" {
  account_id = local.account_id
  name       = "${var.resource_prefix}-backup"

  lifecycle {
    prevent_destroy = true
  }
}

resource "cloudflare_account_token" "backup" {
  account_id = local.account_id
  name       = cloudflare_r2_bucket.backup.name
  policies = [{
    effect = "allow"
    permission_groups = [
      for group in data.cloudflare_account_api_token_permission_groups_list.backup.result : { id = group.id }
      if group.name == "Workers R2 Storage Bucket Item Write"
    ]
    resources = jsonencode({
      "com.cloudflare.edge.r2.bucket.${local.account_id}_default_${cloudflare_r2_bucket.backup.name}" = "*"
    })
  }]
}

# The B2 mirror bucket (threat model G9): a daily rclone sync copies the R2 backup bucket here. A 14-day compliance
# Object Lock and the mirror key's missing deleteFiles mean neither a compromised cluster nor a Cloudflare-account
# takeover can remove a version; the lifecycle prunes a version 45 days after it is hidden (after it left R2), which
# bounds the bucket while keeping every live blob (docs/superpowers/specs/2026-12-03-backup-mirror-design.md).
resource "b2_bucket" "mirror" {
  bucket_name = "${var.resource_prefix}-backup-mirror"
  bucket_type = "allPrivate"

  file_lock_configuration {
    is_file_lock_enabled = true
    default_retention {
      mode = "compliance"
      period {
        duration = 14
        unit     = "days"
      }
    }
  }

  lifecycle_rules {
    file_name_prefix                                       = ""
    days_from_hiding_to_deleting                           = 45
    days_from_starting_to_canceling_unfinished_large_files = 1
  }

  lifecycle {
    prevent_destroy = true
  }
}

# The key the in-cluster mirror job holds: it can list, read, write and hide, but never delete a version (no
# deleteFiles), so a compromised cluster can only add delete markers, which a version_at recovery sees through.
resource "b2_application_key" "mirror" {
  key_name     = "${var.resource_prefix}-backup-mirror"
  bucket_ids   = [b2_bucket.mirror.bucket_id]
  capabilities = ["listBuckets", "listFiles", "readFiles", "writeFiles"]
}

# A second R2 token, read-only on the backup bucket, so the mirror job can read what Velero wrote (Velero's own token is
# write-only). A foothold in the cluster already holds the live data, so this read is accepted (threat model G9).
resource "cloudflare_account_token" "backup_read" {
  account_id = local.account_id
  name       = "${cloudflare_r2_bucket.backup.name}-read"
  policies = [{
    effect = "allow"
    permission_groups = [
      for group in data.cloudflare_account_api_token_permission_groups_list.backup.result : { id = group.id }
      if group.name == "Workers R2 Storage Bucket Item Read"
    ]
    resources = jsonencode({
      "com.cloudflare.edge.r2.bucket.${local.account_id}_default_${cloudflare_r2_bucket.backup.name}" = "*"
    })
  }]

  lifecycle {
    precondition {
      condition     = length([for group in data.cloudflare_account_api_token_permission_groups_list.backup.result : group if group.name == "Workers R2 Storage Bucket Item Read"]) == 1
      error_message = "Cloudflare's permission group \"Workers R2 Storage Bucket Item Read\" was not found."
    }
  }
}
