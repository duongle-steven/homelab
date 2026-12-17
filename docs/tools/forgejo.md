# Forgejo

## What it is for

Forgejo is the homelab's own git server. It holds two kinds of repository:

- org `ops` (private, admins only): `ops/homelab`, what production's Argo CD syncs, changed only by a deploy
  ([Deploy to Forgejo](../how-to/operate/deploy-to-forgejo.md)), and `ops/releases`, the versions Kargo writes for
  our apps ([App delivery](../how-to/operate/app-delivery.md));
- org `ci`: the repositories the in-cluster CI builds, such as the blog ([Argo Workflows](argo-workflows.md)).

Work on the homelab itself happens on GitHub; Forgejo serves production.

It is at `https://git.<domain>` (the sandbox: `https://git.127-0-0-1.nip.io`), and SSH on port 22 of the same name,
both on the LAN Gateway. Choose **Sign in with Kanidm**: accounts come only from Kanidm, made at your first sign-in.

## Who may do what

- `homelab-admins`: site admins (**Site administration**), and owners of org `ci`.
- `homelab-editors`: an account, and members of team `developers` in org `ci`: create repositories there and push
  to the ones they create or an owner adds them to.
- `homelab-users`: an account, reading what is shared with them.

Membership of org `ci` follows the Kanidm groups at each sign-in, and leaving a group removes it. Nobody pushes to
`ops/homelab` by hand: its `master` takes pushes from user `deploy` only, site admins included. The rights of every
tool side by side: [what each group may do](index.md#what-each-group-may-do).

## Common tasks

### See what production runs (admins)

Open `ops/homelab`: its latest commit and tag are the release production syncs. `ops/releases` shows each delivered
app's current version, one file per app.

### Push to a repository in org `ci` (editors and admins)

Editors push to the repositories they created or were added to; owners (admins) to every one.

1. Add your SSH public key: **Settings → SSH / GPG Keys → Add Key**.
2. Clone with the SSH address the repository page shows.
3. Push to the default branch to build and publish; open a pull request to only build. The commit's status
   `ci/pipeline` links the run.

Or clone over HTTPS with an access token (**Settings → Applications → Generate New Token**, scope
`write:repository`) as the password: Kanidm's sign-in does not work for git itself.

### Create a repository (editors and admins)

**+ → New Repository**, owner `ci`. For a website, start from Backstage's template `hugo-site` instead, which writes the
pipeline's files ([Backstage](backstage.md)).

## When it breaks

- **Forgejo does not start:** its init container needs Kanidm's discovery document at every start. Bring Kanidm back
  first; Argo CD syncs production from Forgejo, so it waits too.
- **`Permission denied (publickey)` over SSH:** the key is not on your account, or the address differs from the one the repository page shows.
- **A push to `ops/homelab` is refused:** expected; deploy instead.
- **Sign-in says "Access Denied":** you are in no homelab group.

## More

- [Forgejo's documentation](https://forgejo.org/docs/latest/)
- Why Forgejo, and why only production reads it: [GitOps](../explanation/gitops.md)
