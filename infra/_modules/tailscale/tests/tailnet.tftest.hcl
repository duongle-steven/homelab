# Offline (test/offline/tailscale_test.go runs it): the tailnet's policy, settings and DNS plan as intended, against a
# mock provider (docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md)
mock_provider "tailscale" {}

variables {
  domain      = "example.org"
  gateway_vip = "10.0.0.2"
  dns_vip     = "10.0.0.4"
}

run "policy" {
  command = plan

  assert {
    condition     = tailscale_acl.policy.overwrite_existing_content
    error_message = "a new tailnet already holds Tailscale's default policy: the first apply replaces it"
  }
  assert {
    condition     = jsondecode(tailscale_acl.policy.acl).tagOwners == { "tag:homelab-router" = ["autogroup:admin"] }
    error_message = "only admins own the router's tag"
  }
  assert {
    condition = jsondecode(tailscale_acl.policy.acl).autoApprovers == { routes = {
      "10.0.0.2/32" = ["tag:homelab-router"]
      "10.0.0.4/32" = ["tag:homelab-router"]
    } }
    error_message = "exactly the Gateway's and Blocky's routes are approved, for the router's tag only"
  }
  assert {
    condition = jsondecode(tailscale_acl.policy.acl).grants == [
      { src = ["autogroup:member"], dst = ["10.0.0.2/32"], ip = ["tcp:80", "tcp:443"] },
      { src = ["autogroup:member"], dst = ["10.0.0.4/32"], ip = ["udp:53", "tcp:53"] },
      { src = ["autogroup:member"], dst = ["autogroup:self"], ip = ["*"] },
    ]
    error_message = "members reach the Gateway on 80 and 443, Blocky on 53 and their own devices, nothing else"
  }
  assert {
    condition     = !contains(keys(jsondecode(tailscale_acl.policy.acl)), "ssh") && !contains(keys(jsondecode(tailscale_acl.policy.acl)), "acls")
    error_message = "no Tailscale SSH and no legacy ACL rules beside the grants"
  }
  assert {
    condition     = !strcontains(tailscale_acl.policy.acl, "@")
    error_message = "the policy names no person (no email in git)"
  }
}

run "settings" {
  command = plan

  assert {
    condition = (tailscale_tailnet_settings.tailnet.devices_approval_on && tailscale_tailnet_settings.tailnet.users_approval_on
    && tailscale_tailnet_settings.tailnet.acls_externally_managed_on && tailscale_tailnet_settings.tailnet.devices_auto_updates_on)
    error_message = "device and user approval, the policy managed here, device auto-updates"
  }
  assert {
    condition     = !tailscale_tailnet_settings.tailnet.https_enabled
    error_message = "no HTTPS certificates: they would publish device names in Certificate Transparency logs"
  }
  assert {
    condition     = tailscale_tailnet_settings.tailnet.users_role_allowed_to_join_external_tailnet == "none"
    error_message = "nobody joins another tailnet from this one"
  }
}

run "dns" {
  command = plan

  assert {
    condition     = tailscale_dns_configuration.dns.magic_dns && tailscale_dns_configuration.dns.override_local_dns
    error_message = "MagicDNS on, the tailnet's resolvers override the device's"
  }
  assert {
    condition     = tailscale_dns_configuration.dns.nameservers[*].address == tolist(["10.0.0.4", "194.242.2.4"])
    error_message = "Blocky first, then Mullvad"
  }
  assert {
    condition = length(tailscale_dns_configuration.dns.split_dns) == 1 && alltrue([
      for s in tailscale_dns_configuration.dns.split_dns : s.domain == "example.org" && s.nameservers[*].address == tolist(["10.0.0.4"])
    ])
    error_message = "the domain is split to Blocky"
  }
}

run "empty_vip" {
  command = plan
  variables { gateway_vip = "" }
  expect_failures = [var.gateway_vip]
}

run "malformed_vip" {
  command = plan
  variables { dns_vip = "10.0.0.4/32" }
  expect_failures = [var.dns_vip]
}

run "empty_domain" {
  command = plan
  variables { domain = "" }
  expect_failures = [var.domain]
}
