# The tailnet's policy, settings and DNS (docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md). The router
# (apps/tailscale.yaml) has no auth key: an admin opens the login link in its log once, and the tag it advertises makes
# its key never expire and its routes approved here

locals {
  router = "tag:homelab-router"
  routes = ["${var.gateway_vip}/32", "${var.dns_vip}/32"]
}

# Plain JSON is valid HuJSON. The policy's own "tests" are not used: their sources must be people or tags, and this
# repository names no person; tests/tailnet.tftest.hcl checks the grants instead
resource "tailscale_acl" "policy" {
  # A new tailnet holds Tailscale's default allow-all policy: replace it rather than ask for an import
  overwrite_existing_content = true
  acl = jsonencode({
    tagOwners     = { (local.router) = ["autogroup:admin"] }
    autoApprovers = { routes = { for r in local.routes : r => [local.router] } }
    # Members reach the LAN Gateway (every LAN app, told apart by SNI: Kanidm and the apps' groups decide), Blocky and
    # their own devices. Devices of different people do not reach each other, and the router takes no connection
    grants = [
      { src = ["autogroup:member"], dst = ["${var.gateway_vip}/32"], ip = ["tcp:80", "tcp:443"] },
      { src = ["autogroup:member"], dst = ["${var.dns_vip}/32"], ip = ["udp:53", "tcp:53"] },
      { src = ["autogroup:member"], dst = ["autogroup:self"], ip = ["*"] },
    ]
  })
}

resource "tailscale_tailnet_settings" "tailnet" {
  # A stolen account or a new sign-in adds no device until an admin approves it in the admin console
  devices_approval_on = true
  users_approval_on   = true
  # The console refuses policy edits: git is the only way in
  acls_externally_managed_on = true
  # Certificates would publish every device's name in Certificate Transparency logs
  https_enabled                               = false
  devices_auto_updates_on                     = true
  users_role_allowed_to_join_external_tailnet = "none"
}

# docs/how-to/operate/lan-dns.md: Blocky for everything, Mullvad when Blocky does not answer, the domain only to Blocky
resource "tailscale_dns_configuration" "dns" {
  magic_dns          = true
  override_local_dns = true
  nameservers {
    address = var.dns_vip
  }
  nameservers {
    address = var.fallback_nameserver
  }
  split_dns {
    domain = var.domain
    nameservers {
      address = var.dns_vip
    }
  }
}
