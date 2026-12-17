# Example for a staging (docs/how-to/install/staging.md): production's unit with production renamed staging. Never run.
# staging: B2's mirror key and Telegram's bot from a separate account and chat (B2's daily caps are per account).
include "root" {
  path = find_in_parent_folders("root.hcl")
}

# Argo CD creates namespace infra-secrets when it syncs platform/infra-secrets
dependencies {
  paths = ["../argocd"]
}

dependency "cloudflare" {
  config_path = "../cloudflare"
  # Validation runs before the unit was applied
  mock_outputs                            = { secrets = {} }
  mock_outputs_allowed_terraform_commands = ["validate"]
}

dependency "backup" {
  config_path                             = "../backup"
  mock_outputs                            = { secrets = {} }
  mock_outputs_allowed_terraform_commands = ["validate"]
}

terraform {
  source = "${find_in_parent_folders("_modules")}//secrets"
}

inputs = {
  secrets = merge(dependency.cloudflare.outputs.secrets, dependency.backup.outputs.secrets)
  protect = true
  # Renovate's GitHub App key, only when given (docs/how-to/operate/renovate.md): the state keeps it
  # The key itself (1Password's document through scripts/with-secrets) or a file's path
  github_app_key = get_env("HOMELAB_GITHUB_APP_KEY", "") == "" ? "" : (startswith(get_env("HOMELAB_GITHUB_APP_KEY"), "-----BEGIN") ? get_env("HOMELAB_GITHUB_APP_KEY") : file(get_env("HOMELAB_GITHUB_APP_KEY")))
  # Alertmanager's Telegram bot (docs/how-to/operate/alerts.md): read from the password manager at every deploy
  telegram_bot_token = get_env("HOMELAB_TELEGRAM_BOT_TOKEN", "")
  telegram_chat_id   = get_env("HOMELAB_TELEGRAM_CHAT_ID", "")
  # Glance's weather city, only when given (docs/how-to/operate/glance.md): the state keeps it, git never holds it
  weather_location = get_env("HOMELAB_WEATHER_LOCATION", "")
}
