# zot

## What it is for

zot is the homelab's container registry. The in-cluster CI pushes our own images there (the blog's, for example), and
the cluster's pods pull them; Kargo watches it for new versions ([App delivery](../how-to/operate/app-delivery.md)).
Images from the internet are not mirrored there.

It is at `https://registry.<domain>`, on the LAN Gateway only (the sandbox: `https://registry.127-0-0-1.nip.io`).
Sign in with Kanidm in the browser; the command line uses an API key.

## Who may do what

- `homelab-admins`: pull, push and delete.
- `homelab-editors` and `homelab-users`: pull.

Images reach production without a pull request once pushed, so only the CI (user `ci`) and admins push. Nobody pulls
anonymously; pods pull as the read-only user `puller`. The rights of every tool side by side: [what each group may
do](index.md#what-each-group-may-do).

## Common tasks

### Create an API key and log in from the command line

1. Sign in at `https://registry.<domain>`, open the user menu (top right) and choose **API Keys → Create**. Copy the
   key: zot shows it once.
2. Log in with your Kanidm user name and the key:

   ```sh
   docker login registry.<domain> -u <user>
   ```

   (`podman login` and `skopeo login` take the same arguments.)

### Pull and look at an image

```sh
docker pull registry.<domain>/<repository>:<tag>
skopeo list-tags docker://registry.<domain>/<repository>
```

The web page lists every repository, its tags, its signature and SBOM (the CI attaches both).

### Push an image (admins)

Tag the image with the registry's name and push it:

```sh
docker tag <image> registry.<domain>/<repository>:<tag>
docker push registry.<domain>/<repository>:<tag>
```

A hand-pushed image carries no CI signature, so Kargo's stage `verify` holds it back from production
([App delivery](../how-to/operate/app-delivery.md)). Push through the CI instead whenever you can.

## When it breaks

- **`unauthorized` from `docker login`:** the key was deleted or expired; create a new one.
- **`denied` on push:** you are not in `homelab-admins`.
- **zot does not start:** it reads Kanidm's discovery document at start; bring Kanidm back first.
- **A pod's image pull fails with `401`:** its namespace lacks the `zot-pull` Secret
  ([App delivery](../how-to/operate/app-delivery.md)).

## More

- [zot's documentation](https://zotregistry.dev/)
- Why images are signed and checked: [Supply chain](../how-to/operate/supply-chain.md)
