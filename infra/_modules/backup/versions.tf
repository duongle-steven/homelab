terraform {
  required_version = ">= 1.13"
  required_providers {
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "5.28.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "3.9.1"
    }
    b2 = {
      source  = "Backblaze/b2"
      version = "0.15.0"
    }
  }
}

# CLOUDFLARE_API_TOKEN from the environment (~/.config/homelab/cloudflare.env, loaded by .envrc)
provider "cloudflare" {}

# B2_APPLICATION_KEY_ID and B2_APPLICATION_KEY from the environment (~/.config/homelab/b2.env, loaded by .envrc): a
# management key on a card-less B2 account (its caps are hard-locked at the free tier). Only the restricted mirror key
# below reaches the cluster (docs/superpowers/specs/2026-12-03-backup-mirror-design.md)
provider "b2" {}
