terraform {
  required_version = ">= 1.13"
  required_providers {
    tailscale = {
      source  = "tailscale/tailscale"
      version = "0.30.0"
    }
  }
}

# TAILSCALE_OAUTH_CLIENT_ID and TAILSCALE_OAUTH_CLIENT_SECRET from the environment (~/.config/homelab/tailscale.env,
# loaded by .envrc): a client with the scopes policy_file, dns and feature_settings only, which cannot add a device
provider "tailscale" {}
