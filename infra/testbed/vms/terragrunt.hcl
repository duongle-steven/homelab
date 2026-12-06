include "root" {
  path = find_in_parent_folders("root.hcl")
}

terraform {
  source = "${find_in_parent_folders("_modules")}//testbed-vms"
}

inputs = {
  hosts   = jsondecode(file("${get_terragrunt_dir()}/../metal/hosts.json"))
  network = jsondecode(file("${get_terragrunt_dir()}/../cluster/config.json")).network
  # The sandbox's pull-through caches, forwarded from the bridge (docs/superpowers/specs/2026-12-03-testbed-registry-cache-design.md)
  registry_mirrors = try(jsondecode(file("${get_terragrunt_dir()}/../cluster/config.json")).registry_mirrors, {})
}
