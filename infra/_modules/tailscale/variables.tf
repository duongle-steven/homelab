variable "domain" {
  type        = string
  description = "The environment's domain, split to Blocky (config.json domain)"
  validation {
    condition     = var.domain != ""
    error_message = "domain is empty: the split DNS would name no domain"
  }
}

variable "gateway_vip" {
  type        = string
  description = "The LAN Gateway's address (config.json service_vips.gateway)"
  validation {
    condition     = can(cidrhost("${var.gateway_vip}/32", 0)) && try(cidrhost("${var.gateway_vip}/32", 0) == var.gateway_vip, false)
    error_message = "gateway_vip is not an IPv4 address"
  }
}

variable "dns_vip" {
  type        = string
  description = "Blocky's address (config.json service_vips.dns)"
  validation {
    condition     = can(cidrhost("${var.dns_vip}/32", 0)) && try(cidrhost("${var.dns_vip}/32", 0) == var.dns_vip, false)
    error_message = "dns_vip is not an IPv4 address"
  }
}

# Mullvad's DoH resolver, for names outside the domain when Blocky does not answer (user, 2026-11-28): a choice of
# resolver, not a location setting
variable "fallback_nameserver" {
  type        = string
  description = "The tailnet's second global resolver"
  default     = "194.242.2.4"
}
