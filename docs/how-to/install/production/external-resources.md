# External resources

Production uses a few services outside the home. `just infra deploy production` requires Cloudflare, Tailscale, R2
and B2, and keeps requiring them: a staging is production on other hardware with the same features, and a cluster
without them runs in no home here ([the decision](../../../reference/decisions/outward-features-required.md)). See also the [alternatives](#alternatives) below.

| Provider | Resource | Purpose |
| -------- | -------- | ------- |
| Cloudflare | DNS | the domain's DNS, and the [DNS-01 challenge](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge) for certificates |
| Cloudflare | Tunnel | the public apps, with no port open at home |
| Cloudflare | R2 | OpenTofu's state and the off-site backups |
| Backblaze | B2 | the locked mirror of the backups |
| Tailscale | tailnet | the LAN apps away from home |
| 1Password | vault | production's credentials on the workstation, read by `scripts/with-secrets` |
| Telegram | bot | the alerts' second path |
| ntfy.sh | relay | instant push to iOS for the self-hosted ntfy (poll requests only, no message content) |

## Create credentials

You'll be asked to provide these credentials on first build.

### Cloudflare

`infra/production/cloudflare` (OpenTofu, `infra/_modules/cloudflare`) creates the Tunnel, its DNS record
`homelab-tunnel.<domain>` (the name Gateway `public` points external-dns at) and two DNS tokens (cert-manager's DNS-01 challenge and external-dns), for the
`domain` and `zone` in `infra/production/cluster/config.json`. Their secrets are the unit's sensitive output `secrets`
(`infra/production/secrets` writes them into namespace `infra-secrets`, from where they reach OpenBao;
[Secrets from OpenTofu](../../operate/secrets.md#secrets-from-opentofu)).

1. Buy a domain on Cloudflare, or [transfer it to Cloudflare](https://developers.cloudflare.com/registrar/get-started/transfer-domain-to-cloudflare); set `domain` and `zone` in `config.json`.
2. Enable **Zero Trust** (any team name, the Free plan) so the account can create tunnels.
3. Enable **R2** (R2 Object Storage in the dashboard; it asks for a payment method even on the free tier, which
   OpenTofu's state stays far below).
4. `terragrunt plan` in `infra/production/cloudflare`, then `terragrunt apply` (`just infra deploy production` applies every
   production unit).

### Cloudflare login

OpenTofu takes the account and an OAuth token from `cf`, Cloudflare's CLI (in the dev shell), and `cf` refreshes the
token. Log in once, with no `CLOUDFLARE_API_TOKEN` in the environment (`cf` would use it instead):

```sh
env -u CLOUDFLARE_API_TOKEN cf auth login --no-browser
```

On the consent page, enable **Account API Tokens** (it is off by default): OpenTofu manages the DNS tokens and `lab`
creates the expiring R2 credentials with it. `cf auth whoami` must list `account_api_tokens:create`; otherwise run
`cf auth login --force` and enable it.

`--no-browser` prints a link and a code (handy under WSL). `CLOUDFLARE_ACCOUNT_ID` picks the account when the login
sees several. `just infra check` needs no login.

### Production's secrets on the workstation: 1Password

Every value a person gives production is read from 1Password when a production command runs, and never kept in a
file or exported to the shell ([the design](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-05-workstation-secrets-design.md)). These
values are the state passphrase, Tailscale's and B2's credentials, Glance's city, the football club's address and
Telegram's bot. `~/.config/homelab/secrets.env` holds only their 1Password references. `scripts/with-secrets` reads each
reference with `op.exe read` (1Password's Windows CLI through the desktop app, unlocked by Windows Hello) and runs the
command with the values. `just infra deploy production` runs itself through it, and production's Terragrunt units refuse
to run any other way.

1. On Windows, install the 1Password CLI (`winget install AgileBits.1Password.CLI`) and turn on **Settings → Developer
   → Integrate with 1Password CLI** in the desktop app. `scripts/with-secrets` finds `op.exe` on the PATH, or in WinGet's
   packages when WSL does not carry Windows' PATH (NixOS-WSL). Each run asks for Windows Hello: approve it within
   about a minute, or the read times out.
2. In a vault `Homelab`, create these items (the names and fields are what the references below read):

    | Item | Category | Fields |
    |---|---|---|
    | `state-passphrase` | Password | `password`: the state passphrase (below) |
    | `tailscale-oauth` | Login | `username`: the OAuth client's id · `password`: its secret (no website: save anyway) |
    | `b2-management` | Login | `username`: the keyID · `password`: the applicationKey (no website: save anyway) |
    | `github-app-key` | Document | the App's key file, renamed `private-key.pem` before it is added |
    | `weather` | Password | `password`: the city, as Open-Meteo knows it (`Ho Chi Minh City, Vietnam`) |
    | `football-host` | Password | `password`: the first label of [the football club's address](../../operate/football-club.md#the-address); without the item, leave its line out below |
    | `telegram` | Password | `username`: the chat id · `password`: the bot token |

    Then write the references, readable by you only:

    ```sh
    sh -c 'umask 077; mkdir -p ~/.config/homelab; cat > ~/.config/homelab/secrets.env' <<'ENV'
    HOMELAB_STATE_PASSPHRASE=op://Homelab/state-passphrase/password
    TAILSCALE_OAUTH_CLIENT_ID=op://Homelab/tailscale-oauth/username
    TAILSCALE_OAUTH_CLIENT_SECRET=op://Homelab/tailscale-oauth/password
    B2_APPLICATION_KEY_ID=op://Homelab/b2-management/username
    B2_APPLICATION_KEY=op://Homelab/b2-management/password
    HOMELAB_WEATHER_LOCATION=op://Homelab/weather/password
    HOMELAB_FOOTBALL_HOST=op://Homelab/football-host/password
    HOMELAB_TELEGRAM_BOT_TOKEN=op://Homelab/telegram/password
    HOMELAB_TELEGRAM_CHAT_ID=op://Homelab/telegram/username
    ENV
    ```

3. Check: `scripts/with-secrets sh -c 'echo ok'` prints `ok` after Windows Hello. A reference that does not resolve
   names its variable and stops before the command.

Other production commands that touch OpenTofu's state run the same way, for example
`scripts/with-secrets lab secrets rotate cloudflare.dns-token`. Another password manager replaces `op.exe read` through
`HOMELAB_SECRET_READER` (for example `pass show`).

### State passphrase

Every OpenTofu state is encrypted (OpenTofu's state encryption, PBKDF2 and AES-GCM) with `HOMELAB_STATE_PASSPHRASE`.
Production's is the 1Password item `state-passphrase` (field `password`, 32 random bytes in base64:
`head -c 32 /dev/urandom | base64`). The sandbox's and the testbed's states hold nothing of production's and run
unattended, so their passphrase is a separate one that `.envrc` loads from `~/.config/homelab/local-state.env`:

```sh
sh -c 'umask 077; mkdir -p ~/.config/homelab; printf "export HOMELAB_STATE_PASSPHRASE=%s\n" "$(head -c 32 /dev/urandom | base64)" > ~/.config/homelab/local-state.env'
direnv allow
```

Losing production's makes every production state unreadable, including OpenBao's unseal key and the WireGuard
private key, and with the unseal key every secret in OpenBao: 1Password keeps it with its history.

A state written before encryption (an older sandbox, or production before step 8c) is refused; run the first command
once with `HOMELAB_STATE_MIGRATE=1` (for example `HOMELAB_STATE_MIGRATE=1 just dev`), which reads it unencrypted and
writes it encrypted.

### Rotating the passphrase

1. Production: put the new passphrase in the item `state-passphrase` (1Password keeps the old one in its history), then
   run `HOMELAB_STATE_PASSPHRASE_PREVIOUS='<old>' scripts/with-secrets scripts/rotate-state-passphrase production`.
   The sandbox or the testbed: set `HOMELAB_STATE_PASSPHRASE` to the new passphrase and
   `HOMELAB_STATE_PASSPHRASE_PREVIOUS` to the old one, and run `scripts/rotate-state-passphrase sandbox`.
2. The script reads every unit's state with the old passphrase before it writes any, so a wrong old passphrase changes
   nothing; for production it names the Cloudflare account first. An interrupted rotation can be rerun with the same
   variables.
3. For the local environments, update `local-state.env`; then unset `HOMELAB_STATE_PASSPHRASE_PREVIOUS`.

### Where state lives

Production's state is on R2 through its S3 API (OpenTofu's `s3` backend): bucket `homelab-production-tfstate` (created
on the first `init` by `lab infra state ensure`), one object per unit (`<unit>/tfstate.json`) and a lock file
(`<unit>/tfstate.json.tflock`) while a command runs. Its credentials last one hour and come from `lab infra state
credentials` (an account token for that bucket only, created with the `cf` login), so no token is written to disk; `lab`
keeps the current one in `$XDG_RUNTIME_DIR` (memory-backed, user-only) and reuses it while it lasts 15 more minutes.

`lab` runs with `go run`: after a fresh clone or a dependency bump, build it once (`go -C cli build ./cmd/lab`; `just infra
deploy` does) so the first credential is not cut off by a cold build. An interrupted command can leave the lock behind:
run `terragrunt force-unlock <ID>` in the unit with the ID OpenTofu prints.

The sandbox's state stays in
`.state/sandbox/` (git-ignored, readable by the user only). Both are encrypted.

### Tailscale

`infra/production/tailscale` sets the tailnet's policy, settings and DNS
([the design](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md)); `just infra deploy production` fails
without its OAuth client, since a tailnet left on Tailscale's allow-all default is what the unit removes.

1. Create the tailnet: sign in at [login.tailscale.com](https://login.tailscale.com) with an account that has a passkey
   (it becomes the tailnet's owner). The free Personal plan takes six users.
2. **Settings → Trust credentials → OAuth client** with the scopes `policy_file`, `dns`, `feature_settings` and
   `networking_settings` (the HTTPS certificates setting, outside `feature_settings`: without it the first apply failed
   with `httpsEnabled: calling actor does not have enough permissions`), write access, and nothing else: no `auth_keys` or `devices` (the client cannot add a device). An OAuth client belongs to
   the tailnet, not to a person, and does not expire.
3. Keep it in 1Password as the item `tailscale-oauth` (above), referenced from `secrets.env`.

The first apply replaces Tailscale's default policy (nothing to import); from then on the admin console refuses policy
edits, and the next plan shows any change made behind git's back. The router has no auth key: it logs in once through
the link in its log ([VPN setup](../vpn-setup.md)). Rotate the client by hand
(`lab secrets rotate tailscale.oauth-client` prints the steps): a new one works beside the old.

### Backblaze B2

`infra/production/backup` creates the off-site backup mirror's bucket, its lock, lifecycle and the restricted key
([the design](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-03-backup-mirror-design.md)); `just infra deploy production` reads a B2
management key from 1Password.

1. Create a Backblaze account and **do not add a payment method**: with no card B2 keeps the account's caps locked at
   the free tier, so the mirror can never incur a charge or run away (a `403 transaction_cap_exceeded` is a daily cap
   that resets, not a ban). The free tier gives 10 GB of storage, which the mirror stays under.
2. Create the management key with only what OpenTofu needs: buckets (create, lifecycle, retention and lock) and keys
   (the restricted mirror key, and its rotation). It has no file capability (it cannot read, delete or share the
   backups), no `deleteBuckets` (the bucket is `prevent_destroy`) and no `bypassGovernance`. A key without file
   capabilities can still create the mirror key that has them (checked 2026-12-06). B2's console offers only broad
   key types, so create it through the API, authorizing with a temporary all-capability key from the console that you
   delete afterwards. Run it in your own terminal, so the new key's secret lands only there:

    ```sh
    read -r -p 'temporary keyID: ' id; read -r -s -p 'temporary applicationKey: ' key; echo
    auth=$(curl -sf -u "$id:$key" https://api.backblazeb2.com/b2api/v3/b2_authorize_account)
    curl -sf -H "Authorization: $(echo "$auth" | jq -r .authorizationToken)" \
      "$(echo "$auth" | jq -r .apiInfo.storageApi.apiUrl)/b2api/v3/b2_create_key" \
      -d "$(jq -nc --arg a "$(echo "$auth" | jq -r .accountId)" '{accountId: $a, keyName: "homelab-opentofu",
        capabilities: ["listBuckets","readBuckets","writeBuckets","readBucketRetentions","writeBucketRetentions",
          "readBucketLifecycleRules","writeBucketLifecycleRules","readBucketEncryption","readBucketReplications",
          "readBucketNotifications","readBucketLogging","listKeys","writeKeys","deleteKeys"]}')" |
      jq '{keyID: .applicationKeyId, applicationKey: .applicationKey}'
    unset id key auth
    ```

   It never expires (no `validDurationInSeconds`). Then delete the temporary key in the console.
3. Keep it in 1Password as the item `b2-management` (above), referenced from `secrets.env`.

Rotate the management key by hand (`lab secrets rotate b2.management` prints the steps): a B2 account holds several
keys, so the new one works beside the old.

### ntfy

Nothing to create: ntfy runs in the cluster ([alerts](../../operate/alerts.md)); iOS notifications go through
ntfy.sh's free relay.

## Alternatives

To avoid vendor lock-in, each external provider must have an equivalent alternative that is easy to replace:

- Cloudflare DNS:
    - Update cert-manager and external-dns to use a different provider (by hand: the cluster issuer in `system/cert-manager` and external-dns's provider)
- Cloudflare Tunnel:
    - Use port forwarding if it's available
    - Create a small VPS in the cloud and utilize Wireguard to route traffic via it
    - Access everything via VPN
    - See also [awesome tunneling](https://github.com/anderspitman/awesome-tunneling)
- ntfy.sh (iOS relay):
    - Android only, or an Apple push setup of your own (see ntfy's docs on `upstream-base-url`)
    - Any other [integration supported by Grafana Alerting](https://grafana.com/docs/grafana/latest/alerting/alerting-rules/manage-contact-points/integrations/#list-of-supported-integrations)
