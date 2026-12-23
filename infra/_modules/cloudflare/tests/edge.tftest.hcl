# Offline (test/cloudflare_test.go runs it): the edge rules plan as intended, against a mock provider
mock_provider "cloudflare" {
  override_data {
    target = data.cloudflare_accounts.this
    values = { result = [{ id = "account", name = "account", type = "standard", created_on = "2026-01-01T00:00:00Z", legacy_flags = null, managed_by = null, settings = null }] }
  }
  override_data {
    target = data.cloudflare_zone.zone
    values = { id = "00000000000000000000000000000001" }
  }
  override_data {
    target = data.cloudflare_account_api_token_permission_groups_list.dns
    values = { result = [
      { id = "read", name = "Zone Read", category = "zone", is_selectable = true, scopes = ["com.cloudflare.api.account.zone"] },
      { id = "write", name = "DNS Write", category = "dns", is_selectable = true, scopes = ["com.cloudflare.api.account.zone"] },
    ] }
  }
  override_data {
    target = data.cloudflare_rulesets.zone
    values = { rulesets = [
      { id = "0000000000000000000000000000f4ee", kind = "managed", phase = "http_request_firewall_managed", name = "Cloudflare Managed Free Ruleset", description = "", last_updated = "2026-01-01T00:00:00Z", version = "1" },
      { id = "000000000000000000000000000000a5", kind = "managed", phase = "http_request_firewall_managed", name = "Cloudflare OWASP Core Ruleset", description = "", last_updated = "2026-01-01T00:00:00Z", version = "1" },
      { id = "ddos", kind = "managed", phase = "ddos_l7", name = "DDoS L7 ruleset", description = "", last_updated = "2026-01-01T00:00:00Z", version = "1" },
    ] }
  }
}

variables {
  resource_prefix = "homelab-test"
  domain          = "example.org"
  zone_name       = "example.org"
  docs_host       = "someone.github.io"
}

run "edge" {
  command = plan

  assert {
    condition     = cloudflare_dns_record.tunnel.name == "homelab-tunnel.example.org" && !cloudflare_dns_record.tunnel.proxied
    error_message = "the tunnel's record is the name Gateway public's external-dns target names (system/istio-system/templates/gateway.yaml), not proxied"
  }

  assert {
    condition     = cloudflare_dns_record.docs.name == "homelab.example.org" && cloudflare_dns_record.docs.type == "CNAME" && cloudflare_dns_record.docs.content == "someone.github.io" && !cloudflare_dns_record.docs.proxied
    error_message = "the documentation's name points at GitHub Pages, DNS only: Pages issues its own certificate for it (.github/workflows/docs.yaml)"
  }

  assert {
    condition     = cloudflare_zone_setting.min_tls_version.setting_id == "min_tls_version" && cloudflare_zone_setting.min_tls_version.value == "1.2"
    error_message = "the edge refuses TLS 1.0 and 1.1"
  }
  assert {
    condition     = cloudflare_zone_setting.security_header.value.strict_transport_security.enabled && cloudflare_zone_setting.security_header.value.strict_transport_security.max_age == 15552000 && !cloudflare_zone_setting.security_header.value.strict_transport_security.include_subdomains && !cloudflare_zone_setting.security_header.value.strict_transport_security.preload
    error_message = "HSTS for six months, without the subdomains or preload"
  }

  assert {
    condition     = cloudflare_ruleset.rate_limit.phase == "http_ratelimit" && cloudflare_ruleset.rate_limit.kind == "zone"
    error_message = "the rate limit is the zone's http_ratelimit entry point"
  }
  assert {
    condition     = length(cloudflare_ruleset.rate_limit.rules) == 1
    error_message = "the Free plan allows one rate-limiting rule"
  }
  assert {
    condition     = cloudflare_ruleset.rate_limit.rules[0].action == "block"
    error_message = "the rule blocks"
  }
  assert {
    condition     = contains(cloudflare_ruleset.rate_limit.rules[0].ratelimit.characteristics, "ip.src") && contains(cloudflare_ruleset.rate_limit.rules[0].ratelimit.characteristics, "cf.colo.id")
    error_message = "counted per client IP (cf.colo.id is required by the API)"
  }
  assert {
    condition     = cloudflare_ruleset.rate_limit.rules[0].ratelimit.requests_per_period == var.rate_limit_requests && cloudflare_ruleset.rate_limit.rules[0].ratelimit.period == var.rate_limit_period
    error_message = "the threshold comes from the variables"
  }
  assert {
    condition     = cloudflare_ruleset.rate_limit.rules[0].ratelimit.period == 10 && cloudflare_ruleset.rate_limit.rules[0].ratelimit.mitigation_timeout == 10
    error_message = "the Free plan counts over 10 s and blocks for 10 s"
  }
  assert {
    condition     = !strcontains(cloudflare_ruleset.rate_limit.rules[0].expression, "http.host")
    error_message = "the Free plan's expression may use only the path"
  }
}

run "managed_rules" {
  command = plan

  assert {
    condition     = cloudflare_ruleset.managed.phase == "http_request_firewall_managed" && cloudflare_ruleset.managed.kind == "zone"
    error_message = "the managed rules are the zone's http_request_firewall_managed entry point"
  }
  assert {
    condition     = length(cloudflare_ruleset.managed.rules) == 1 && cloudflare_ruleset.managed.rules[0].action == "execute"
    error_message = "the entry point runs one managed ruleset"
  }
  assert {
    condition     = cloudflare_ruleset.managed.rules[0].action_parameters.id == "0000000000000000000000000000f4ee"
    error_message = "it runs the Free Managed Ruleset, found by name among the zone's managed rulesets"
  }
}

run "no_free_managed_ruleset" {
  command = plan

  override_data {
    target = data.cloudflare_rulesets.zone
    values = { rulesets = [] }
  }

  expect_failures = [cloudflare_ruleset.managed]
}

# The apex redirects to www, the blog's canonical name (docs/superpowers/specs/2026-11-21-blog-design.md), keeping the
# path and query; the apex record exists only so Cloudflare answers for it
run "redirect" {
  command = plan

  assert {
    condition     = cloudflare_ruleset.redirect.phase == "http_request_dynamic_redirect" && cloudflare_ruleset.redirect.kind == "zone"
    error_message = "the redirect is the zone's http_request_dynamic_redirect entry point"
  }
  assert {
    condition     = length(cloudflare_ruleset.redirect.rules) == 1
    error_message = "one rule: the apex"
  }
  assert {
    condition     = strcontains(cloudflare_ruleset.redirect.rules[0].expression, "http.host eq \"${var.domain}\"")
    error_message = "only the apex is redirected"
  }
  assert {
    condition     = strcontains(cloudflare_ruleset.redirect.rules[0].action_parameters.from_value.target_url.expression, "https://www.${var.domain}") && strcontains(cloudflare_ruleset.redirect.rules[0].action_parameters.from_value.target_url.expression, "http.request.uri.path")
    error_message = "to www, keeping the path"
  }
  assert {
    condition     = cloudflare_ruleset.redirect.rules[0].action_parameters.from_value.status_code == 301 && cloudflare_ruleset.redirect.rules[0].action_parameters.from_value.preserve_query_string
    error_message = "permanently, keeping the query"
  }
  assert {
    condition     = cloudflare_dns_record.apex.proxied && cloudflare_dns_record.apex.type != "CNAME" && cloudflare_dns_record.apex.name == var.domain
    error_message = "the apex is a proxied record, not a CNAME"
  }
  assert {
    condition     = length(cloudflare_ruleset.rate_limit.rules) == 1
    error_message = "the Free plan's one rate-limiting rule is unchanged"
  }
}
