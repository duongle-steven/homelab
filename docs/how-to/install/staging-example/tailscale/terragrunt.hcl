# Example for a staging (docs/how-to/install/staging.md): production's unit with production renamed staging. Never run.
# staging: a tailnet of its own. This unit owns the whole tailnet's policy, settings and split DNS: applied on
# production's tailnet it would replace them with the staging's addresses.
include "root" {
  path = find_in_parent_folders("root.hcl")
}

# The tailnet's policy, settings and DNS (docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md)
terraform {
  source = "${find_in_parent_folders("_modules")}//tailscale"

  # Required: a tailnet left on Tailscale's allow-all default is what this unit removes, so a deploy without the OAuth
  # client fails here rather than skip it. Parsing needs neither (just infra check); the values are never printed
  before_hook "tailscale_oauth_client" {
    commands = ["plan", "apply", "destroy", "import", "refresh"]
    execute = ["sh", "-c", <<-EOT
      [ -n "$TAILSCALE_OAUTH_CLIENT_ID" ] && [ -n "$TAILSCALE_OAUTH_CLIENT_SECRET" ] || { echo 'TAILSCALE_OAUTH_CLIENT_ID and TAILSCALE_OAUTH_CLIENT_SECRET are not set: see docs/how-to/install/production/external-resources.md (~/.config/homelab/tailscale.env)' >&2; exit 1; }
    EOT
    ]
  }
}

locals {
  config = jsondecode(file("${get_terragrunt_dir()}/../cluster/config.json"))
}

inputs = {
  domain      = local.config.domain
  gateway_vip = local.config.service_vips.gateway
  dns_vip     = local.config.service_vips.dns
}
