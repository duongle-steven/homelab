# Example for a staging (docs/how-to/install/staging.md): production's unit with production renamed staging. Never run.
# staging: its own unseal key in its own state; never production's.
include "root" {
  path = find_in_parent_folders("root.hcl")
}

# Argo CD creates namespace openbao when it syncs platform/openbao
dependencies {
  paths = ["../argocd"]
}

terraform {
  source = "${find_in_parent_folders("_modules")}//openbao"
}

inputs = {
  protect = true
}
