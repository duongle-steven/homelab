# Offline (test/offline/backup_mirror_tofu_test.go runs it): the B2 mirror bucket, its restricted key and the read-only
# R2 token plan as intended, against mock providers (docs/superpowers/specs/2026-12-03-backup-mirror-design.md)
mock_provider "b2" {}

mock_provider "cloudflare" {
  override_data {
    target = data.cloudflare_accounts.this
    values = { result = [{ id = "account", name = "account", type = "standard", created_on = "2026-01-01T00:00:00Z", legacy_flags = null, managed_by = null, settings = null }] }
  }
  override_data {
    target = data.cloudflare_account_api_token_permission_groups_list.backup
    values = { result = [
      { id = "write", name = "Workers R2 Storage Bucket Item Write", category = "r2", is_selectable = true, scopes = ["com.cloudflare.edge.r2.bucket"] },
      { id = "read", name = "Workers R2 Storage Bucket Item Read", category = "r2", is_selectable = true, scopes = ["com.cloudflare.edge.r2.bucket"] },
    ] }
  }
}

variables {
  resource_prefix = "homelab-test"
}

run "mirror" {
  command = plan

  assert {
    condition     = !contains(b2_application_key.mirror.capabilities, "deleteFiles") && contains(b2_application_key.mirror.capabilities, "writeFiles")
    error_message = "the mirror key can write (and hide) but never delete a file version"
  }
  assert {
    condition     = b2_bucket.mirror.file_lock_configuration[0].default_retention[0].mode == "compliance" && b2_bucket.mirror.file_lock_configuration[0].default_retention[0].period[0].duration == 14
    error_message = "the mirror bucket has a 14-day compliance Object Lock"
  }
  assert {
    condition     = b2_bucket.mirror.lifecycle_rules[0].days_from_hiding_to_deleting == 45
    error_message = "the lifecycle prunes a hidden version 45 days after it leaves R2"
  }
  assert {
    condition     = [for g in cloudflare_account_token.backup_read.policies[0].permission_groups : g.id] == ["read"]
    error_message = "the R2 mirror token is read-only (the Bucket Item Read group only, never write or delete)"
  }
}
