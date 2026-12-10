# Offline (test/offline/secrets_module_test.go runs it): Glance substitutes the city into its YAML config before
# parsing it, so a city that would change that YAML is refused (deferred minors, Glance's final review)
mock_provider "wireguard" {}

variables {
  kubeconfig = "/dev/null"
}

run "a_city" {
  command = plan
  variables {
    weather_location = "Ho Chi Minh City, Vietnam"
  }
}

run "yaml_in_the_city" {
  command = plan
  variables {
    weather_location = "Saigon: #1"
  }
  expect_failures = [var.weather_location]
}

run "a_newline" {
  command = plan
  variables {
    weather_location = "Saigon\nx: y"
  }
  expect_failures = [var.weather_location]
}
