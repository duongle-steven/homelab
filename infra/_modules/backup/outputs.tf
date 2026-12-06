# Written into OpenBao (infra/<env>/secrets, platform/infra-secrets), where system/velero's ExternalSecrets read them.
# The endpoint holds the account id, so it travels in the credentials file (endpoint_url, read by
# velero-plugin-for-aws), never in git.
output "secrets" {
  sensitive = true
  value = {
    "velero/repository" = {
      cloud = <<-EOT
        [default]
        aws_access_key_id = ${cloudflare_account_token.backup.id}
        aws_secret_access_key = ${sha256(cloudflare_account_token.backup.value)}
        endpoint_url = https://${local.account_id}.r2.cloudflarestorage.com
      EOT
    }
    "velero/encryption" = {
      password = random_password.repository.result
    }
    # The mirror job's rclone config (threat model G9): the read-only R2 source and the restricted B2 destination. One
    # OpenBao secret, mounted read-only into system/backup-mirror's CronJob.
    "backup-mirror/rclone" = {
      "rclone.conf" = <<-EOT
        [r2]
        type = s3
        provider = Cloudflare
        access_key_id = ${cloudflare_account_token.backup_read.id}
        secret_access_key = ${sha256(cloudflare_account_token.backup_read.value)}
        endpoint = https://${local.account_id}.r2.cloudflarestorage.com

        [b2]
        type = b2
        account = ${b2_application_key.mirror.application_key_id}
        key = ${b2_application_key.mirror.application_key}
      EOT
    }
  }
}

# R2's S3 endpoint for Velero's location (infra/production/argocd passes it as global.backupS3Url): the data mover
# reads only the location's s3Url, not the credentials file's endpoint_url
output "endpoint" {
  value = "https://${local.account_id}.r2.cloudflarestorage.com"
}
