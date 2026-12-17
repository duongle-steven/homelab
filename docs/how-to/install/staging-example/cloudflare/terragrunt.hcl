# Example for a staging (docs/how-to/install/staging.md): production's unit with production renamed staging. Never run.
# staging: its own zone (the page's recommendation); the DNS tokens and the Tunnel are then the zone's.
include "root" {
  path = find_in_parent_folders("root.hcl")
}

terraform {
  source = "${find_in_parent_folders("_modules")}//cloudflare"
}

locals {
  config = jsondecode(file("${get_terragrunt_dir()}/../cluster/config.json"))
}

inputs = {
  resource_prefix = "homelab-staging"
  domain          = local.config.domain
  zone_name       = local.config.zone
  # GitHub Pages of the seed repository's owner (https://github.com/<owner>/<repo>)
  docs_host = "${split("/", local.config.seed_repository)[3]}.github.io"
}
