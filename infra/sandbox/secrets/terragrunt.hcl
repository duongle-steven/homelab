include "root" {
  path = find_in_parent_folders("root.hcl")
}

# Argo CD creates namespace infra-secrets when it syncs platform/infra-secrets
dependencies {
  paths = ["../argocd"]
}

terraform {
  source = "${find_in_parent_folders("_modules")}//secrets"
}

inputs = {
  # A placeholder for Glance's weather: production's city is given to OpenTofu, never written in git
  weather_location = "Reykjavik"
  # GitHub Actions' read-only token on a runner (.github/actions/sandbox), so Backstage is not held to the 60 anonymous
  # requests an hour that runners share; empty for just dev at home
  backstage_github_token = get_env("HOMELAB_SANDBOX_GITHUB_TOKEN", "")
}
