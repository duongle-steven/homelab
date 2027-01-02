# Development sandbox

The sandbox is a local k3d cluster (one k3s server) for testing changes on a feature branch before they are merged into
`master`.

## Prerequisites

See [Requirements](requirements.md): x86_64 Linux with Docker (WSL 2 included), Nix, at least 8 GiB of memory for
Docker and 30 GiB of disk. `just dev` checks them first.

## From a fork

The sandbox's Argo CD syncs from the repository that `seed_repository` in `infra/sandbox/cluster/config.json` names,
and `just dev` pushes your commit to its branch `sandbox`. To run it from your own fork:

1. Fork the repository on GitHub and clone your fork.
2. Set `seed_repository` in `infra/sandbox/cluster/config.json` to your fork's URL, and commit it.
3. Run `just dev --tests smoke`. A plain `just dev` tests what your branch changed, so on an unchanged branch it
   builds nothing.

## Build

```sh
git switch master
nix develop
just dev --tests smoke
```

`just dev` runs Terragrunt in `infra/sandbox`: the unit `cluster` creates the k3d cluster with k3s's own networking
(Flannel, kube-proxy, ServiceLB) and the localhost proxy, the unit `argocd` bootstraps ArgoCD; then it runs the tests.
State stays on your machine (`.state/`).

### The image caches

The node pulls images through pull-through caches, one per registry (docker.io, ghcr.io, quay.io, registry.k8s.io,
code.forgejo.org). They run outside the cluster, so `just dev-clean` and `just dev-fresh` keep them and a rebuilt
sandbox downloads only what changed. You need to do nothing for them:

- **Before it builds a cluster**, `just dev` fills them one image at a time (`scripts/warm-image-cache`; `--list` prints
  the images). The node pulls dozens at once, and on a slow link a cache's own download then times out after 15 seconds
  (fixed in `registry:3`), so it would never keep that image.
- **After the tests**, `scripts/warm-image-cache --node` adds what the node pulled without them.
- **An image expires** a week after its first download, and the next build downloads it again.
- **What a cache does not have or cannot fetch**, and any other registry's images, the node pulls directly.
- **GitHub Actions** runs without them (`HOMELAB_SANDBOX_CACHE=0`): each runner starts empty.

To empty one, delete it with its volume:

```sh
docker rm -f k3d-homelab-cache-docker-io
docker volume rm homelab-cache-docker-io
```

The next time the cluster is created (`just dev-fresh`) makes it again. A new registry version or config
(`infra/_modules/k3d/cache.yml`) reaches the caches then too, on the same volumes.

!!! note

    The first build takes about 25 minutes. Running `just dev` again on an existing sandbox takes about a minute.

!!! warning

    A sandbox built before step 8e (namespace `global-secrets`) needs `just dev-fresh` once: its OpenBao configured
    itself on first start with role `writer` bound to `global-secrets`, so `generated-secrets` cannot push to it.

## Explore

`just` uses the sandbox kubeconfig automatically. For `kubectl` in your own shell, point it at the same file first:

```sh
export KUBECONFIG=$PWD/infra/sandbox/kubeconfig.yaml  # from the repository root
```

- <https://argocd.127-0-0-1.nip.io> (user `admin`, password: `kubectl -n argocd get secret argocd-initial-admin-secret
  -o jsonpath='{.data.password}' | base64 -d`)
- <https://draw.127-0-0-1.nip.io>
- <https://grafana.127-0-0-1.nip.io> ("Sign in with Kanidm", or user `admin` with `kubectl -n grafana get secret
  grafana-admin -o jsonpath='{.data.admin-password}' | base64 -d`)
- <https://registry.127-0-0-1.nip.io> (zot: [zot](../../tools/zot.md))
- <https://git.127-0-0-1.nip.io> (Forgejo; "Sign in with Kanidm", or user `forgejo_admin` with `kubectl -n forgejo get
  secret forgejo-admin -o jsonpath='{.data.password}' | base64 -d`; `ops/homelab` stays empty until `TestForgejoDeploy`
  runs `lab infra forgejo sync` and `push`; SSH on `127.0.0.1:22`)
- <https://budget.127-0-0-1.nip.io> (Actual Budget) and <https://paperless.127-0-0-1.nip.io> (each app only when its
  group is deployed, e.g. `just dev --apps actualbudget,paperless`: [Sandbox
  tests](../operate/sandbox-tests.md#groups-the-sandbox-runs-what-the-specs-need)): log in with Kanidm (paperless also
  has a local `admin`, password in OpenBao `secret/paperless/generated/admin`, property `PAPERLESS_ADMIN_PASSWORD`)
- <https://drive.127-0-0-1.nip.io> (OpenCloud): log in with Kanidm and accept the consent page once
- <https://home.127-0-0-1.nip.io>, <https://drop.127-0-0-1.nip.io>, <https://speedtest.127-0-0-1.nip.io>

On Windows with WSL, open these from the Windows browser.

Everything goes through the Gateway `istio-system/gateway` (Istio), which ServiceLB serves on the k3d node; a localhost
proxy (`homelab-dev-proxy`, recreated when the node's address changes) forwards `127.0.0.1:80/443/22` to it, because
Windows cannot reach ports Docker publishes under WSL mirrored networking. The tests connect to the node directly. The
Argo CD CLI works through it with `--grpc-web`.

On Wi-Fi, Windows changes the interface's automatic metric with the link's speed, and WSL's mirrored networking answers
each change by removing and adding the address again: whatever connects through it at that moment can fail. The tests
open a page again when Chromium reports it (`ERR_NETWORK_CHANGED`). `ip -ts monitor address route` shows the changes; a
fixed metric stops them, in an administrator's PowerShell (`-AutomaticMetric Enabled` undoes it):

```powershell
Set-NetIPInterface -InterfaceAlias Wi-Fi -AutomaticMetric Disabled -InterfaceMetric 40
```

Certificates are issued by a local CA that is recreated with the cluster. Trust it in your browser: without it the pages
warn, and a passkey cannot be made at all (WebAuthn refuses a site with a certificate error). Export it, then on Windows
double-click `homelab-dev-ca.crt` → Install Certificate → Current User → Trusted Root Certification Authorities, and
restart the browser. A rebuilt sandbox has a new CA: install the new one and delete the old one in `certmgr.msc`:

```sh
kubectl -n cert-manager get secret homelab-dev-ca -o jsonpath='{.data.ca\.crt}' | base64 -d > homelab-dev-ca.crt
```

### Identity

Kanidm (<https://auth.127-0-0-1.nip.io>) runs in the sandbox, and every app logs in to it directly with its own OAuth2
client. The test accounts and their groups:

| Test account | Role group | Access groups |
|---|---|---|
| `dev-admin` | `homelab-admins` | `homelab-budget`, `homelab-documents`, `homelab-files` |
| `dev-editor` | `homelab-editors` | `homelab-documents`, `homelab-files` |
| `dev-viewer` | `homelab-users` | `homelab-budget` |
| `dev-outsider` | (none, refused) | (none) |

The identity tests use the sandbox-only client `smoke` (`platform/kanidm`).

Kanidm accepts passkeys only. The identity tests enrol a software passkey for each test account the first time they run,
through a reset token from `idm_admin`, and keep it in the Secret `identity-test-credentials` in namespace `kanidm`. A
browser cannot use that passkey.

To sign in as a test account by hand, give it a passkey of your own beside the tests' one:

```sh
ENV=sandbox scripts/onboard-user --reset dev-admin
```

Open the link it prints, add a passkey, keep the one named `test-passkey`, and save. The tests keep signing in with
theirs. When the tests enrol an account again (a rebuilt sandbox, or an entry missing from the Secret), they replace its
credentials, yours included: run `--reset` again.

What each group may do in the tools: [Use the tools](../../tools/index.md#what-each-group-may-do).

Actual Budget admits only `homelab-budget`, paperless only `homelab-documents` (members of `homelab-admins` become
paperless superusers), OpenCloud only `homelab-files` (members of `homelab-admins` get the Admin role, the others User).

Argo CD and Grafana keep their local `admin` account, Forgejo its `forgejo_admin`; zot has a `ci` account for automation
(password in OpenBao `secret/zot/generated/ci`; [reading it](../operate/secrets.md#reading-a-generated-value)).

If the tests cannot sign in as an account (its passkey was removed by hand, for example), delete its entry and the next
run enrols it again:

```sh
kubectl -n kanidm patch secret identity-test-credentials --type json -p '[{"op":"remove","path":"/data/dev-admin"}]'
```

Group membership in the sandbox (and the testbed) is declared in `platform/kanidm/values-local.yaml`; people added by
hand with `scripts/onboard-user` are removed from those groups on the next reconcile.

## Make changes

Work on a feature branch created from `master`, and run the basic checks before opening a pull request into `master`:

```sh
git switch master && git pull
git switch -c feat/harness-the-sun
# ...edit, then for every changed chart or app file:
scripts/render-chart platform/kanidm
scripts/render-chart platform/kanidm dev
# the basic checks: the offline tests among them (test/e2e's specs need a cluster)
direnv exec . scripts/ci-check all
mkdocs build --strict
git commit -am "feat: harness the sun"
just dev   # pushes this commit to the branch sandbox and runs every sandbox test on it
git push -u origin feat/harness-the-sun   # then open a PR into master
```

ArgoCD in the sandbox syncs the GitHub branch `sandbox`. `just dev` force-pushes the commit you are on to it (so commit
first) and runs the specs the branch's changes can affect (`test/scopes.yaml`; nothing when only docs or comments
changed), so a branch is tested before its pull request ([sandbox tests](../operate/sandbox-tests.md)).

Only the components listed in `system/argocd/values-dev.yaml` are synced: system and platform charts in the `root`
ApplicationSet, apps in the `apps` ApplicationSet.

- **Apps** are app-template values files, `apps/<name>.yaml`. The `apps` ApplicationSet pins the app-template version
  and passes the environment: write hosts as `<host>.{{ .Values.global.baseDomain }}`, and attach public apps to `{{
  .Values.global.publicGateway }}` (the Cloudflare Tunnel Gateway in production, the LAN Gateway in the sandbox).
- **System and platform components** are wrapper charts; one that needs sandbox-specific settings gets a
  `values-dev.yaml` next to its `values.yaml`, and what the sandbox shares with the [testbed](testbed.md) (the local CA,
  the tests' fixtures, no Telegram or Cloudflare) goes in `values-local.yaml`, loaded before it.

Check how ArgoCD will render something with:

```sh
scripts/render-chart apps/excalidraw.yaml dev
scripts/render-chart platform/kanidm dev
```

## What runs where

The sandbox runs every component and app except what needs real hardware, the internet's side of the homelab or
production's data. The authoritative lists are `system/argocd/values-dev.yaml` (sandbox), `values-testbed.yaml`
(testbed) and `values.yaml` (production: every `system/*` and `platform/*`, every app).

| | Sandbox | Testbed | Production |
|---|---|---|---|
| Networking: Istio (Gateways, ambient mesh), egress, cert-manager | yes | Istio, cert-manager | yes |
| Storage | csi-driver-host-path | Ceph | Ceph |
| Addresses | ServiceLB on the k3d node | kube-vip | kube-vip |
| Security: Kyverno, Falco, Trivy Operator, the public scan | yes | no | yes |
| Observability: Prometheus, Alertmanager, Loki, OpenTelemetry, Tempo, Kiali, Grafana | yes | no | yes |
| Backups: Velero (to versitygw), CloudNativePG | yes | no | yes (to R2) |
| Identity and secrets: Kanidm, OpenBao, External Secrets, rotation | yes | no | yes |
| Git and CI: Forgejo, zot, Argo Workflows and Events, the golden path | yes | no | yes |
| Backstage (built from the checkout) | yes | no | after its first release |
| Apps: Actual Budget, Excalidraw, Glance, Matrix, ntfy, PairDrop, Speedtest | yes | no | yes |
| Cloudflare Tunnel, external-dns, Renovate, Jellyfin and its *arr apps, Tailscale, WireGuard, the blog | no | no | yes |

In the sandbox, everything outside the core runs only when a run needs it: its groups, chosen from the specs a run
selects, the components the branch changes and `just dev --apps` ([Sandbox
tests](../operate/sandbox-tests.md#groups-the-sandbox-runs-what-the-specs-need)).

## Resource usage

Measured on a fresh k3d sandbox with all components running and every namespace in the ambient mesh (working-set memory
per namespace from Prometheus; the node total from `docker stats` of `k3d-homelab-dev-server-0`; the k3d load balancer
and the localhost proxy add about 25 MiB):

| Namespace | RAM |
|---|---|
| paperless (with Redis) | 926 MiB |
| grafana | 833 MiB |
| monitoring-system | 790 MiB |
| argocd | 637 MiB |
| istio-system (istiod 103, Gateways 110, istio-cni 59, ztunnel 25) | 300 MiB |
| cert-manager (with trust-manager) | 228 MiB |
| opencloud | 205 MiB |
| forgejo | 175 MiB |
| external-secrets | 158 MiB |
| glance (Homepage before it: 141 MiB) | 18 MiB, 2026-12-05 |
| kanidm | 122 MiB |
| zot | 119 MiB |
| kube-system (CoreDNS, local-path, metrics-server, ServiceLB) | 116 MiB |
| actualbudget | 83 MiB |
| pairdrop | 69 MiB |
| speedtest | 22 MiB |
| excalidraw | 13 MiB |
| k3s itself (API server, etcd, controllers, kubelet, containerd; outside any container: node total minus the rows above) | about 3.1 GiB |
| **Node total** | **7.89 GiB** |

## After a restart

The sandbox survives a WSL or Docker restart: its containers start again (`k3d cluster start homelab-dev` if they do
not) and keep their addresses. `just dev` makes each container's address on the k3d network static when it builds the
cluster, because Docker otherwise gives a restarted container any free address, and k3s's etcd then refuses to start
("not a member of the etcd cluster": its member address is the old one). A sandbox built before that needs `just
dev-fresh` once after such a restart; check with `docker inspect -f '{{json .NetworkSettings.Networks}}'
k3d-homelab-dev-server-0` (a static address shows in `IPAMConfig`).

On WSL, a full `C:` drive crashes the whole VM (kernel panics with SIGBUS, reports in
`%LOCALAPPDATA%\Temp\wsl-crashes`): the sandbox's disk grows inside WSL's virtual disk on `C:`, so keep about 30 GB free
there during the suite.

Never beside [testbed](testbed.md): `just dev` refuses while testbed's VMs run (`just testbed-stop`), and both refuse
with less than 30 GB free on `C:`.

## Clean up

```sh
just dev-clean  # terragrunt run --all destroy in infra/sandbox: the cluster, the proxy and the kubeconfig (not the image caches)
```

## Differences from production

- Certificates come from a local CA instead of Let's Encrypt
- Only accessible from the host machine
- No Renovate (production only)
- Forgejo runs one PostgreSQL instance (CloudNativePG) instead of three; Argo CD syncs GitHub branch `sandbox`, not
  Forgejo (the tests push a commit with the checkout's tree to `ops/homelab`)
- No Cloudflare Tunnel: excalidraw uses the LAN Gateway `gateway` instead of `public`
- No kube-vip: ServiceLB serves the Gateway on the k3d node instead of a kube-vip address
