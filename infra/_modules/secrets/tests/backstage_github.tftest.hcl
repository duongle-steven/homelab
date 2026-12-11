# Offline (test/offline/secrets_module_test.go runs it): only the sandbox writes Backstage's GitHub token, empty at home
mock_provider "wireguard" {}

# The kept values are unknown until applied, which leaves the whole map unknown at plan
override_module {
  target  = module.github_app_key
  outputs = { value = "" }
}

override_module {
  target  = module.weather_location
  outputs = { value = "" }
}

variables {
  kubeconfig = "/dev/null"
}

run "production_writes_none" {
  command = plan
  assert {
    condition     = !contains(nonsensitive(keys(local.secrets)), "backstage/github")
    error_message = "a null token wrote backstage/github"
  }
}

run "sandbox_at_home_writes_it_empty" {
  command = plan
  variables {
    backstage_github_token = ""
  }
  assert {
    condition     = contains(nonsensitive(keys(local.secrets)), "backstage/github")
    error_message = "the sandbox's empty token did not write backstage/github, which its ExternalSecret reads"
  }
}

run "a_runner_writes_its_token" {
  command = plan
  variables {
    backstage_github_token = "ghs_example"
  }
  assert {
    condition     = nonsensitive(local.secrets["backstage/github"].token) == "ghs_example"
    error_message = "the token is not backstage/github's property token, which Backstage's ExternalSecret reads"
  }
}
