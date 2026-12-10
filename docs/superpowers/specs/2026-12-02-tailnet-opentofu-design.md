# The tailnet through OpenTofu

12b-3a, step 4 (after Kanidm's passkeys). Tailscale stays a long time *(user, 2026-11-29)*: Headscale needs step 13's VPS.
Until now everything on the tailnet was a hand step: approving `homelab-router`'s routes, the split DNS to Blocky and the
Mullvad fallback (`docs/how-to-guides/lan-dns.md`), and an auth key written to OpenBao by hand
(`docs/getting-started/vpn-setup.md`). Tailscale's default policy lets every device reach every other, so one family
phone taken over reaches everyone's devices. This step puts the tailnet's policy and settings in git, where they are
reviewed and cannot drift.

No tailnet exists yet *(user, 2026-12-02)*: it is created for this step, so nothing is imported. Tailscale's free
Personal plan takes six users since April 2026 (Tailscale's pricing v4), enough for the household: no paid plan.

## Decided *(user, 2026-12-02)*

- Only what fits and is secure; nothing is in because a list named it. Claude weighed each item:
  - in: the policy (ACL), route auto-approval, DNS, device and user approval;
  - out: Tailnet Lock (every family device signed from a trusted one: much friction, little gain at home), per-app
    rules (every LAN app shares the Gateway's VIP, told apart by SNI: Kanidm and the apps' groups keep that line), and
    an auth key (below).
- The router logs in once through the login link in its log, as upstream's does, but tagged: no auth key exists
  anywhere.
- The OAuth client's secret sits in a plain file until 12b-3c moves the workstation's secrets behind a command.

## Approaches

1. **A unit with an auth key.** A single-use tagged key the unit hands to OpenBao. A valid key then sits in OpenBao, the
   Secret and the state for up to a day after each deploy (a running router never uses the new one), and with
   `preauthorized` whoever reads it adds a device tagged as the router, whose routes the policy approves by itself: the
   tailnet's DNS and Gateway traffic. Without `preauthorized` that device waits for approval, but the OAuth client
   still needs the `auth_keys` scope.
2. **A unit without a key, the router logging in through its link (chosen).** Upstream's router has no key either
   (`TS_AUTH_ONCE`, the login link in its log; its policy and DNS are hand-set in the console). Here the router also
   advertises `tag:homelab-router`, so the admin who opens the link makes a tagged device, whose key does not expire.
   Nothing to steal; the OAuth client cannot add devices. Each reinstall costs one link opened from `kubectl logs`.
3. **Hand configuration, documented** (upstream's way). The policy stays outside git: nobody reviews it and it drifts.

## Design

- **The unit.** `infra/_modules/tailscale` (provider `tailscale/tailscale` 0.30.0), applied as
  `infra/production/tailscale`; production only (the sandbox and the testbed run no tailscale). Inputs from
  `infra/production/cluster/config.json`: `domain` and `service_vips.gateway`, `service_vips.dns`. The fallback resolver
  (Mullvad `194.242.2.4`, DoH) is a module input with that default, not a location setting.
- **Required in production** *(Claude's call)*: `just infra deploy production` fails early, naming `tailscale.env`, when
  the OAuth client is missing, rather than skipping the unit: a new tailnet left on Tailscale's allow-all default is
  what this step removes. `just infra check` and the offline tests need no credential (validation and the mocked
  `tofu test` call no API).
- **The credential.** An OAuth client made by hand in the admin console (the unit cannot make its own credential), with
  the scopes the resources need and nothing more: the policy file, DNS and the tailnet settings; no `auth_keys`, no
  devices. Its id and secret reach the provider as `TAILSCALE_OAUTH_CLIENT_ID` and `TAILSCALE_OAUTH_CLIENT_SECRET` from
  `~/.config/homelab/tailscale.env` (mode 600, loaded by `.envrc` when present), like `state.env`. It never enters state
  or the cluster. An OAuth client does not expire and belongs to the tailnet, not to a person. Leaked, it can still
  open the policy between devices already in, point the tailnet's DNS elsewhere or turn approvals off, but it cannot
  add a device; the next plan shows any change made behind git's back. Cloudflare keeps `cf auth login` (short-lived
  tokens); upstream moved every provider to long-lived tokens in `pass` on 2026-11-07 for one way that fits all,
  which 12b-3c weighs when it picks the command.
- **The policy** (`tailscale_acl`, HuJSON rendered from the inputs; no email or user name in git):
  - `tagOwners`: `tag:homelab-router` owned by `autogroup:admin`;
  - `autoApprovers`: the two `/32` routes (Gateway and Blocky) approved for `tag:homelab-router` only;
  - `grants`: `autogroup:member` to the Gateway's VIP on TCP 80 and 443 and to Blocky's VIP on UDP and TCP 53;
    `autogroup:member` to `autogroup:self` (a person's own devices); nothing else: devices of different people do not
    reach each other, the router itself takes no connection, no Tailscale SSH;
  - the policy's own `tests` where they can be written without naming a person (else the `tofu test` below carries
    them).
- **Settings** (`tailscale_tailnet_settings`): device approval and user approval on (a stolen account or a new
  sign-in adds no device until an admin approves, in the admin console), the policy externally managed (the console
  refuses edits), HTTPS certificates off (they would publish device names in Certificate Transparency logs), device
  auto-updates on.
- **DNS** (`tailscale_dns_configuration`, the console's hand steps in `lan-dns.md`): MagicDNS on, override local DNS on,
  global nameservers Blocky's VIP and Mullvad, split DNS for `domain` to Blocky's VIP.
- **The router** (`apps/tailscale.yaml`): no `TS_AUTHKEY` and no ExternalSecret `tailscale-auth`; `TS_AUTH_ONCE`,
  `--advertise-tags=tag:homelab-router` beside its routes, and a boot timeout long enough to wait for the admin (upstream
  uses `TS_BOOT_TIMEOUT=24h`). It keeps its node key in Secret `tailscale` as today, so a restart needs no login.
  The admin who opens the link owns the tag, so the device is tagged (no key expiry) and its routes are approved by the
  policy. OpenBao's `tailscale/auth-key` path and the docs' hand key go.
- **The rotation catalog.** The OAuth client as a workstation secret, rotated by hand in the console.
- **Proof.** `tofu test` with a mocked provider (as `infra/_modules/cloudflare/tests`): the policy grants only the
  VIPs and ports above, holds no `@` (no email), auto-approves exactly the two routes for the tag; the settings; the
  DNS. A render test that `apps/tailscale.yaml` has no auth key and advertises the tag. A production spec
  `TailnetRouter` (label `production`) reads `tailscale status --json` in the router's pod and checks it is tagged
  `tag:homelab-router` and both routes are its primary routes (approved by the policy, not by hand). Its first run is
  12b-3b's deploy.
- **Docs.** `docs/installation/production/external-resources.md` (create the tailnet, sign in as owner with an account
  that has a passkey, the OAuth client and its scopes, `tailscale.env`), `docs/getting-started/vpn-setup.md` (the
  router's login link after each install, removing the old router device; inviting a person and approving their
  device), `lan-dns.md`'s tailnet section (now the unit), the threat model (G3's "Tailscale with an ACL" and G5),
  `CLAUDE.md`'s 12b-3a line and its production checklist.

## Left to the builder

- The exact OAuth scope names and whether one scope covers the settings, from Tailscale's scope reference.
- Whether each setting above is available on the Personal plan (drop one that is not, and say so in the docs).
- Whether the policy's `tests` can use `autogroup:member` as a source, or need a tagged stand-in.
- `users_role_allowed_to_join_external_tailnet`: the most restrictive value Tailscale accepts.
- How containerboot shows the login link and waits without a key (the variable names, the log line the docs quote).

## Limits

- A reinstalled cluster's router registers as a new device and waits for the link to be opened; the old one stays
  offline in the console until removed by hand (the docs say so).
- Tailscale's coordination server is trusted: without Tailnet Lock, Tailscale itself could add a device. Accepted
  until Headscale (step 13).
- The policy limits devices to the two VIPs, not apps: a person on the tailnet reaches every LAN app's sign-in page,
  and Kanidm decides.
