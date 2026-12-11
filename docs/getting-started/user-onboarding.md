# User onboarding

=== "For user"

    ## Create user

    Ask an admin to create your account, provide the following information:

    - [ ] Full name (John Doe)
    - [ ] Select a username (`johndoe`)
    - [ ] Email address (`johndoe@example.com`)

    ## Install companion apps

    For all users:

    - [ ] A password manager (I personally recommend [Bitwarden](https://bitwarden.com/download))
    - [ ] A [Matrix chat client](https://matrix.org/clients) (optional, you can use the web version)

    For technical users:

    - [ ] [Docker](https://docs.docker.com/engine/install)
    - [ ] [Nix](https://nixos.org/download) and [direnv](https://direnv.net) (optional, but highly recommended)
    - [ ] [Lens](https://k8slens.dev) (optional, you can use the included `kubectl` or `k9s` command in the tools container)

=== "For admin"

    Add the person to one of the three role groups (`admins`, `editors` or `users`), and optionally to the access groups `budget`, `documents` and `files`:

    ```sh
    ENV=production ./scripts/onboard-user johndoe "John Doe" "johndoe@example.com" users budget files
    ```

    The script prints the `idm_admin` password for the login prompt and ends with a credential reset link.
    Let the user scan the QR code or follow the link on their phone or laptop to set up a passkey: every homelab group requires one
    (no password, no TOTP). Ask them to add a second passkey from the same link or later from Kanidm's profile page, on another device
    or a security key, so one lost device does not lock them out.

    A person who lost every passkey gets a new link: `ENV=production ./scripts/onboard-user --reset johndoe`.

    The role group decides access to the admin tools: `admins` administer Grafana, Argo CD and the registry; `editors` edit Grafana dashboards, sync Argo CD apps and push images; `users` view and pull. In Forgejo, every role group gets an account on first login; `admins` are site admins.

    Apps with personal data only admit their access group, whatever the role group:

    | Kanidm group | App | Access |
    |---|---|---|
    | `homelab-budget` | Actual Budget | an account on first login (the first one becomes the server owner: see above) |
    | `homelab-documents` | paperless | an account on first login with the permissions of the paperless group `homelab-documents` (documents, tags, mail rules…, created at every start; groups set in the paperless UI are replaced at each login); members of `homelab-admins` also become superusers |
    | `homelab-files` | OpenCloud | an account on first login (Kanidm asks once to consent); members of `homelab-admins` get the Admin role, the others User; the role follows the groups at each login |

    ## Where everything is

    Every address is `https://<name>.<domain>`, reachable on the home LAN and from the tailnet only (except the public
    apps). Glance (`home.`) lists them all, with a monitor of each.

    | Address | App | Who gets in |
    |---|---|---|
    | `home.` | Glance, the start page | everyone on the LAN or tailnet (no sign-in) |
    | `auth.` | Kanidm: your profile, passkeys | every person |
    | `chat.` | Matrix (FluffyChat on tuwunel) | every person, through Kanidm |
    | `budget.` | Actual Budget | `homelab-budget` |
    | `paperless.` | paperless | `homelab-documents` |
    | `drive.` | OpenCloud | `homelab-files` |
    | `jellyfin.`, `jellyseerr.` | Jellyfin, Seerr | Jellyfin's own accounts |
    | `prowlarr.`, `radarr.`, `sonarr.` | Jellyfin's download stack | each app's own login (below) |
    | `transmission.` | its torrent client | user `admin`, its password generated in OpenBao (`jellyfin/generated/transmission`, also the Secret `jellyfin/transmission-auth`); enter the same login in Radarr's and Sonarr's download client |
    | `draw.`, `speedtest.` | Excalidraw, Speedtest | everyone (Excalidraw is public) |
    | `grafana.`, `argocd.`, `ci.`, `kargo.`, `backstage.`, `git.`, `registry.` | the admin tools | the role groups, as below |
    | `ntfy.` | alerts to phones | the `phone` user ([alerts](../how-to-guides/alerts.md)) |

    ## Claim the first-login apps before anyone else

    Some apps make the first person who signs in their administrator. That is each app's own design, not this
    repository's: none of them takes an administrator from the configuration. Sign in to each as an admin right after it is
    first deployed (in production, right after the stage `all`), before telling anyone it exists:

    | App | What the first person gets | Who can be first |
    |---|---|---|
    | Matrix (tuwunel) | server admin: the admin room, deactivating accounts | anyone with a Kanidm account |
    | Actual Budget | server owner: user management, every budget file | only `homelab-budget`, so add yourself first |
    | Jellyfin | its setup wizard creates the administrator account | anyone on the LAN or tailnet |
    | Seerr | its setup wizard links Jellyfin with that administrator | anyone on the LAN or tailnet |
    | Prowlarr, Radarr, Sonarr | "Authentication required": the first visitor sets the login | anyone on the LAN or tailnet |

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

    To offboard someone, remove them from their groups (or delete the person) in Kanidm **and** delete their API keys in the registry: zot keeps the groups from their last login for existing keys. Also disable the user in Forgejo: their access tokens and SSH keys keep working after Kanidm removes the person. OpenCloud keeps the files of removed people; delete their account in OpenCloud's user management.
