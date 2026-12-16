# Cloudflare resources of one environment (upstream nixos's module): the Tunnel the public Gateway is published
# through, its DNS record, and DNS tokens for cert-manager (DNS01) and external-dns. Their secrets are the output
# `secrets`; step 8 writes them into OpenBao.

# The account the token belongs to: no account id in the repository
data "cloudflare_accounts" "this" {
  lifecycle {
    postcondition {
      condition     = length(self.result) == 1
      error_message = "The Cloudflare token must see exactly one account (scope it to yours)."
    }
  }
}

locals {
  account_id = data.cloudflare_accounts.this.result[0].id
}

data "cloudflare_zone" "zone" {
  filter = {
    name    = var.zone_name
    account = { id = local.account_id }
  }
}

data "cloudflare_account_api_token_permission_groups_list" "dns" {
  account_id = local.account_id
  scope      = "com.cloudflare.api.account.zone"

  # Cloudflare renaming a group would otherwise create tokens without it
  lifecycle {
    postcondition {
      condition     = length([for group in self.result : group if contains(["Zone Read", "DNS Write"], group.name)]) == 2
      error_message = "Cloudflare's permission groups \"Zone Read\" and \"DNS Write\" were not both found."
    }
  }
}

locals {
  dns_policies = [{
    effect = "allow"
    permission_groups = [
      for group in data.cloudflare_account_api_token_permission_groups_list.dns.result : { id = group.id }
      if contains(["Zone Read", "DNS Write"], group.name)
    ]
    resources = jsonencode({
      "com.cloudflare.api.account.zone.${data.cloudflare_zone.zone.id}" = "*"
    })
  }]
}

resource "random_password" "tunnel_secret" {
  length  = 64
  special = false
}

resource "cloudflare_zero_trust_tunnel_cloudflared" "homelab" {
  account_id    = local.account_id
  name          = "${var.resource_prefix}-tunnel"
  config_src    = "local"
  tunnel_secret = base64encode(random_password.tunnel_secret.result)
}

# Not proxied, not accessible. Just a record for auto-created CNAMEs by external-dns: Gateway public's
# external-dns.kubernetes.io/target (system/istio-system/templates/gateway.yaml) names it, so the name is fixed, not
# resource_prefix's (a record is the zone's, and each environment has its own domain). It once was
# homelab-production-tunnel while the Gateway pointed at homelab-tunnel: every public host answered Cloudflare's 1016
# (docs/how-to/install/production/first-deploy.md); TestPublicTunnelTarget keeps the two equal
resource "cloudflare_dns_record" "tunnel" {
  zone_id = data.cloudflare_zone.zone.id
  type    = "CNAME"
  name    = "homelab-tunnel.${var.domain}"
  content = "${cloudflare_zero_trust_tunnel_cloudflared.homelab.id}.cfargotunnel.com"
  proxied = false
  ttl     = 1 # Auto
}

# The documentation, published by .github/workflows/docs.yaml to GitHub Pages, which serves it under this name: DNS
# only, since Pages issues the name's certificate itself (a proxied record hides the name from its check)
resource "cloudflare_dns_record" "docs" {
  zone_id = data.cloudflare_zone.zone.id
  type    = "CNAME"
  name    = "homelab.${var.domain}"
  content = var.docs_host
  proxied = false
  ttl     = 1 # Auto
}

# The apex answers only to redirect to www, the blog's canonical name (docs/how-to/operate/blog.md): a proxied record
# so Cloudflare serves the apex, pointing at the discard prefix 100:: (RFC 6666), which nothing ever reaches since the
# redirect below answers first. Not a CNAME: the apex may hold other records later (mail)
resource "cloudflare_dns_record" "apex" {
  zone_id = data.cloudflare_zone.zone.id
  type    = "AAAA"
  name    = var.domain
  content = "100::"
  proxied = true
  ttl     = 1 # Auto
}

# https://<domain>/<path>?<query> → https://www.<domain>/<path>?<query>, permanently. Its own phase: the rate limit's
# single rule stays as it is
resource "cloudflare_ruleset" "redirect" {
  zone_id     = data.cloudflare_zone.zone.id
  name        = "${var.resource_prefix}-redirect"
  description = "The apex to www"
  kind        = "zone"
  phase       = "http_request_dynamic_redirect"
  rules = [{
    ref         = "apex_to_www"
    description = "The apex to www, keeping the path and query"
    expression  = "(http.host eq \"${var.domain}\")"
    action      = "redirect"
    action_parameters = {
      from_value = {
        status_code           = 301
        preserve_query_string = true
        target_url = {
          expression = "concat(\"https://www.${var.domain}\", http.request.uri.path)"
        }
      }
    }
  }]
}

# TLS 1.0 and 1.1 refused at the edge (the public scan's deprecated-tls, 2026-12-12): every browser and phone the public
# apps serve speaks 1.2 or 1.3; the zone's default is 1.0
resource "cloudflare_zone_setting" "min_tls_version" {
  zone_id    = data.cloudflare_zone.zone.id
  setting_id = "min_tls_version"
  value      = "1.2"
}

# HSTS at the edge for every proxied host (the public scan's http-missing-security-headers, 2026-12-12): six months,
# not the subdomains (the LAN apps are on the same domain, outside Cloudflare) and not preloaded (a preload outlives this
# zone's settings for months); the other headers are the public routes' own (test/offline/public_surface_test.go)
resource "cloudflare_zone_setting" "security_header" {
  zone_id    = data.cloudflare_zone.zone.id
  setting_id = "security_header"
  value = {
    strict_transport_security = {
      enabled            = true
      max_age            = 15552000
      include_subdomains = false
      preload            = false
      nosniff            = false
    }
  }
}

resource "cloudflare_account_token" "external_dns" {
  account_id = local.account_id
  name       = "${var.resource_prefix}-external-dns"
  policies   = local.dns_policies
}

resource "cloudflare_account_token" "cert_manager" {
  account_id = local.account_id
  name       = "${var.resource_prefix}-cert-manager"
  policies   = local.dns_policies
}

# One rate limit per client IP on the whole zone (docs/how-to/operate/public-surface.md): the Free plan allows one rule,
# counted over 10 s and blocking for 10 s, whose expression may use only the path, so it cannot name the Tunnel's
# hosts. Nothing else in the zone is proxied; a proxied host added later gets it too. Per-account limits stay the
# apps' own (ntfy's per-visitor limits)
resource "cloudflare_ruleset" "rate_limit" {
  zone_id     = data.cloudflare_zone.zone.id
  name        = "${var.resource_prefix}-rate-limit"
  description = "One client IP's requests to the public apps"
  kind        = "zone"
  phase       = "http_ratelimit"
  rules = [{
    ref         = "per_ip"
    description = "Block a client IP over the threshold"
    expression  = "(http.request.uri.path wildcard \"/*\")"
    action      = "block"
    ratelimit = {
      # cf.colo.id: the API requires it beside the IP
      characteristics     = ["cf.colo.id", "ip.src"]
      period              = var.rate_limit_period
      requests_per_period = var.rate_limit_requests
      mitigation_timeout  = 10
    }
  }]
}

# The WAF's managed rules: the zone's managed entry point runs the Free plan's Free Managed Ruleset. Cloudflare creates no
# entry point on a Free zone (the plan of 2026-11-07 found none), and the ruleset's id is not published: it is found by
# name among the managed rulesets the zone may run
data "cloudflare_rulesets" "zone" {
  zone_id = data.cloudflare_zone.zone.id
}

locals {
  waf_managed_rulesets  = [for ruleset in data.cloudflare_rulesets.zone.rulesets : ruleset if ruleset.kind == "managed" && ruleset.phase == "http_request_firewall_managed"]
  free_managed_rulesets = [for ruleset in local.waf_managed_rulesets : ruleset if can(regex("(?i)free", ruleset.name))]
}

resource "cloudflare_ruleset" "managed" {
  zone_id     = data.cloudflare_zone.zone.id
  name        = "${var.resource_prefix}-managed"
  description = "The WAF's managed rules"
  kind        = "zone"
  phase       = "http_request_firewall_managed"
  rules = [{
    ref         = "free_managed"
    description = "Run the Free Managed Ruleset"
    expression  = "true"
    action      = "execute"
    action_parameters = {
      id = one(local.free_managed_rulesets[*].id)
    }
  }]

  lifecycle {
    precondition {
      condition     = length(local.free_managed_rulesets) == 1
      error_message = "Expected one managed WAF ruleset named Free, found: ${jsonencode(local.waf_managed_rulesets[*].name)}."
    }
  }
}
