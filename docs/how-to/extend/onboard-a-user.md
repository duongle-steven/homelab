# User onboarding

How groups, clients and passkeys fit together: [Identity](../../explanation/identity.md).

## Where everything is

Every app is at `https://<name>.<domain>` (the `domain` of `infra/<env>/cluster/config.json`), reachable only on the
home LAN or from the tailnet (Tailscale on), except the public apps. Which apps a deployment runs is its own choice:
Glance (`home.<domain>`) lists that deployment's apps with a link and a monitor each, so start there.

| Address | App | Who gets in |
|---|---|---|
| `home.` | Glance, the start page | everyone on the LAN or tailnet (no sign-in) |
| `auth.` | Kanidm: your profile and passkeys | every person |
| `chat.` | Matrix (FluffyChat; phone apps use the server `matrix.<domain>`) | every person, through Kanidm |
| `budget.` | Actual Budget | `homelab-budget` |
| `paperless.` | paperless | `homelab-documents` |
| `drive.` | OpenCloud | `homelab-files` |
| `drop.`, `speedtest.` | PairDrop, Speedtest | everyone on the LAN or tailnet |
| `grafana.`, `argocd.`, `ci.`, `kargo.`, `kiali.`, `git.`, `registry.` | the admin tools | the role groups (below) |
| `www.`, `draw.`, `football-club.` (a stand-in), `ntfy.` | the blog, Excalidraw, [the football club](../operate/football-club.md), ntfy: public | everyone; ntfy's topic only with the `phone` user ([alerts](../operate/alerts.md)) |

Other apps of the catalog (`apps/`) keep accounts of their own instead of Kanidm's: their guide says how to sign in.

How to use each app, for the people who use it: [Using the apps](../../apps/index.md).

=== "For user"

    ## Create user

    Ask an admin to create your account, provide the following information:

    - [ ] Full name (John Doe)
    - [ ] Select a username (`johndoe`)
    - [ ] Email address (`johndoe@example.com`)

    ## Install companion apps

    For all users, on the phone:

    - [ ] [Tailscale](https://tailscale.com/download): every app but the public ones is on the home LAN only;
      with Tailscale on, they work away from home too
    - [ ] Somewhere to keep passkeys: the phone's own (iCloud Keychain, Google Password Manager) or a password manager
      such as 1Password or Bitwarden. Kanidm signs in with passkeys only; add a second one on another device

    Apps with a phone client worth installing:

    | App | Phone client | Sign in |
    |---|---|---|
    | Matrix | [FluffyChat](https://fluffychat.im) (Android, iOS) | server `matrix.<domain>`, sign in with Kanidm (SSO) |

    Everything else is a web page: open it in the phone's browser and use "Add to Home Screen" (Actual Budget, Glance,
    PairDrop, paperless, OpenCloud). Apps with accounts of their own may have phone clients too: see their guides. Not
    tried yet: paperless's community apps (Paperless Mobile, Swift
    Paperless) cannot sign in through Kanidm and would need an API token from paperless's profile page; OpenCloud's own
    apps need a Kanidm client of their own, which is not there yet (until then its web page uploads files).

    For admins, on the phone: [ntfy](https://ntfy.sh) for the alerts ([alerts](../operate/alerts.md)) and
    Telegram, their second path.

    For technical users:

    - [ ] [Docker](https://docs.docker.com/engine/install)
    - [ ] [Nix](https://nixos.org/download) and [direnv](https://direnv.net) (optional, but highly recommended)
    - [ ] [Lens](https://k8slens.dev) (optional: the dev shell has `kubectl` and `k9s`)

=== "For admin"

    Add the person to one of the three role groups (`admins`, `editors` or `users`), and optionally to the access groups
    `budget`, `documents` and `files`:

    ```sh
    ENV=production ./scripts/onboard-user johndoe "John Doe" "johndoe@example.com" users budget files
    ```

    The script prints the `idm_admin` password for the login prompt and ends with a credential reset link.
    Let the user scan the QR code or follow the link on their phone or laptop to set up a passkey: every homelab group
    requires one
    (no password, no TOTP). Ask them to add a second passkey from the same link or later from Kanidm's profile page, on
    another device
    or a security key, so one lost device does not lock them out.

    A person who lost every passkey gets a new link: `ENV=production ./scripts/onboard-user --reset johndoe`.

    To give someone who already has an account another group (an access group, or yourself `budget` before claiming
    Actual Budget), run the same command again: for an existing person it only adds the groups, keeps the name, mail
    and passkeys, and prints no link. It never removes a group (`kanidm group remove-members`, as `idm_admin`).

    Sign in to the apps with your own account and its passkey. `admin` and `idm_admin` (below) manage Kanidm only:
    they are in no homelab group, so no app lets them in.

    The role group decides access to the admin tools: [what each group may
    do](../../tools/index.md#what-each-group-may-do).

    Apps with personal data only admit their access group, whatever the role group:

    | Kanidm group | App | Access |
    |---|---|---|
    | `homelab-budget` | Actual Budget | an account on first login (the first one becomes the server owner: see above) |
    | `homelab-documents` | paperless | an account on first login with the permissions of the paperless group `homelab-documents` (documents, tags, mail rules…, created at every start; groups set in the paperless UI are replaced at each login); members of `homelab-admins` also become superusers |
    | `homelab-files` | OpenCloud | an account on first login (Kanidm asks once to consent); members of `homelab-admins` get the Admin role, the others User; the role follows the groups at each login |

    ## Claim the first-login apps before anyone else

    Some apps make the first person who signs in their administrator. That is each app's own design, not this
    repository's: none of them takes an administrator from the configuration. Sign in to each as an admin right after it
    is
    first deployed (in production, right after the stage `all`), before telling anyone it exists:

    | App | What the first person gets | Who can be first |
    |---|---|---|
    | Matrix (tuwunel) | server admin: the admin room, deactivating accounts | anyone with a Kanidm account |
    | Actual Budget | server owner: user management, every budget file | only `homelab-budget`, so add yourself first |

    Other apps of the catalog keep accounts of their own, and some of them make whoever opens them first their
    administrator (a setup wizard, or a login page asking for the first credentials): open each such app your deployment
    runs right after it is deployed, before anyone else can reach it, and keep its credentials in the password manager.

    Forgejo, paperless, OpenCloud, Grafana, Argo CD and the registry take their administrators from the Kanidm groups at
    every login, so nobody claims them by arriving first.

    ## Break-glass accounts

    Kanidm has two built-in accounts beside the people, each with a generated password in the Secret
    `kanidm/kanidm-admin-passwords`. Use them only through `scripts/onboard-user` or a `kanidm` command, never for daily
    work, and never give them a passkey of a person:

    - `idm_admin` manages identities: people, groups and their members, credential reset links. `onboard-user` and
      `kanidm group add-members` use it.
    - `admin` manages the server itself: OAuth2 clients, the domain, the account policy. kaniop does that work from git
      (`KanidmOAuth2Client`, `KanidmGroup`), so a person rarely needs it.

    Kanidm splits the two so that a script adding people cannot change how sign-in works, and the reverse. A person in
    `homelab-admins` is an administrator of the apps, not of Kanidm: groups and people still change through `idm_admin`.

    To grant access to an existing person later: `kanidm group add-members homelab-budget johndoe --name idm_admin`.

    To offboard someone, taking them out of Kanidm is not enough, because what they made earlier keeps working:

    1. Kanidm: remove them from their groups, or delete the person.
    2. zot: delete their API keys (a key keeps the groups of its owner's last sign-in).
    3. Forgejo: disable the user (their access tokens and SSH keys keep working).
    4. OpenCloud: delete their account in its user management once their files are no longer needed.

## Everyone gets "Access Denied"

One person refused is a missing group. Everyone refused, admins included, is a group or a client that kaniop did not
finish. This lists them, and prints nothing when all is well (a group's `PosixInitialized` is always false here):

```sh
kubectl get kanidmgroups,kanidmoauth2clients -A -o json | jq -r '.items[]
  | [.status.conditions[]? | select(.type != "PosixInitialized") | .status] as $done
  | select($done == [] or any($done[]; . != "True"))
  | "\(.kind) \(.metadata.namespace)/\(.metadata.name)"'
```

On a cluster just built, give it ten minutes. Past that, restart kaniop, which starts over on every resource
([why it gets stuck](../../explanation/identity.md#one-identity-provider)):

```sh
kubectl -n kanidm rollout restart deployment/kanidm-kaniop
```
