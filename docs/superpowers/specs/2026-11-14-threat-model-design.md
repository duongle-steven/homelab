# The homelab's threat model

Status: a draft for review, 2026-11-14. The user asked for it in chat on 2026-11-14: review what is or will be exposed (Kanidm for Headscale,
Matrix, the step-13 VPS) before it is, rather than one service at a time. Decisions marked *(user)* were made in chat; *(Claude's call)* marks
proposals open to review. Nothing here is built yet: each gap names the step that would close it.

## Intent

One place that says what the homelab protects, from whom, where an attacker could come in, what already stands in the way, and what is
missing, so that each later step (OpenTelemetry, Backstage, the blog, 12b-3, 13, 18b) is checked against it instead of discovering its own
risks late. It is a living document: a step that adds an entry point updates it.

## What is worth protecting

| Asset | Where | Losing it means |
| --- | --- | --- |
| Every secret | OpenBao (raft on a PVC), its unseal key in production's encrypted state on R2 | everything below |
| Personal data | Actual Budget, paperless, OpenCloud, Matrix, (Immich, step 17) | privacy of the family's documents, money, files, chats |
| Identity | Kanidm (people, groups, OAuth2 clients) | every app's sign-in |
| The deploy path | GitHub `master` → `lab infra forgejo push` → `ops/homelab` → Argo CD (cluster-admin) | the whole cluster |
| The signing key | OpenBao transit `ci-signing` | what Kyverno trusts as built by the golden path |
| Backups | R2 (Velero, Kopia), the OpenBao snapshot | recovery after any of the above |
| The home network | the Archer C64, the family's devices | a foothold beyond the homelab |

## Who it is protected from

- **The internet at large** (scanners, botnets, credential stuffing): the realistic threat for anything public.
- **A compromised dependency** (an image, a chart, a GitHub Action, a Renovate update): the supply chain.
- **A device on the home LAN** (a compromised laptop, phone or IoT device): the network is flat today.
- **A member of org `ci` or of `homelab-editors`** acting beyond their role, or whose account is taken over.
- **Later, strangers running code on purpose** (the teaching app, 18b).

Out of scope *(user, 2026-11-14)*: a targeted attacker with physical access to the house (the disks are unencrypted, an accepted risk since
15d), and the providers themselves (Cloudflare, GitHub, AWS, Kanidm's and Argo's maintainers).

## Entry points

| # | Entry point | Today | Planned |
| --- | --- | --- | --- |
| E1 | Public apps through the Cloudflare Tunnel (blog, excalidraw, ntfy) | only rendered (12b-3) | Kanidm for Headscale (13); Matrix if federated |
| E2 | The LAN Gateway (every admin app, Kanidm, Forgejo SSH) | sandbox | production (12b-3) |
| E2c | Backstage (Backstage-1, LAN Gateway only): homelab-admins and homelab-editors sign in with Kanidm; it reads the cluster (no Secrets, ConfigMaps, logs or exec), Argo CD (read-only) and the repository Argo CD syncs; its token creates repositories in org `ci` | sandbox (Backstage-1) | production once its image is released |
| E2d | Kargo (app delivery, LAN Gateway only): homelab-admins administer and homelab-editors view through Kanidm (public client, PKCE); its controller writes Forgejo's `ops/releases` as user `kargo` and syncs the Applications annotated for it | sandbox (app delivery) | production |
| E2e | Glance (the start page, LAN Gateway only, no sign-in): its pod fetches and parses outside feeds, weather and markets (egress 443); visitors' browsers load icons from `cdn.jsdelivr.net` and feed thumbnails from their sites. Held by nobody, a read-only root filesystem, no capability, no ServiceAccount token and nothing but the weather's city in the pod; feed text auto-escaped, no widget that renders raw HTML (`docs/how-to-guides/glance.md`) | sandbox (Glance step) | production (12b-3) |
| E2b | OTLP into the gateway Collector (traces from the Istio Gateways, Argo CD, Grafana) | sandbox (OpenTelemetry step) | inside the cluster only: `allow-otlp` names the senders, nothing routes to it |
| E3 | The nodes' own ports from the LAN (SSH, the API server, etcd, the kubelet, flannel's VXLAN) | production's nodes | |
| E4 | The step-13 VPS (SSH, WireGuard, Headscale, DERP/STUN on a public address) | none | 13 |
| E5 | The supply chain (images, charts, Actions, Renovate's pull requests) | GitHub, the sandbox | |
| E6 | The in-cluster CI running a Containerfile (org `ci`) | sandbox (10f); Backstage's template creates repositories there (admins only, Backstage-1) | 18b's learners |
| E7 | The workstation's admin path (admin kubeconfigs, the state passphrase, SSH keys, Cloudflare and GitHub sessions) | in use | |
| E8 | Accounts outside the homelab (GitHub, Cloudflare, AWS, the domain's registrar) | in use | AWS (13) |

## What already stands in the way

- **No inbound port at home** (CGNAT, double NAT): the internet reaches the homelab only through the Tunnel, which connects outbound.
- **The public surface (15f):** Gateway `public` admits only an allow-list of namespaces and hosts, every public route is proxied, Cloudflare's
  WAF managed rules and one zone rate limit, nuclei weekly from inside. ntfy denies by default, has no sign-up and no attachments.
- **Identity:** Kanidm OIDC with PKCE for every app; apps with personal data admit only their access group.
- **Inside the cluster:** ambient mesh with strict mTLS and default-deny `AuthorizationPolicy` per namespace (6b, 6c), default-deny egress for
  pods (6d-2), Pod Security `baseline` enforced and `restricted` audited by Kyverno (15b-1), `seccomp-default` (15h), secrets encrypted at rest
  in etcd (15d), OpenBao behind ESO with per-namespace stores (8a).
- **Supply chain (15a, 15e):** pinned versions, gitleaks, Trivy on new images in pull requests, the Trivy Operator on running images, lab's image
  signed, 10f's images signed, zizmor on the workflows, push protection on GitHub.
- **Deploy path (10c):** production deploys only `origin/master` whose checks and sandbox passed, pushed by a user only the workstation holds.
- **Detection (15c, 15g):** the API server's and OpenBao's audit logs with alerts, Falco, the Trivy alerts, every alert to ntfy and Telegram.
- **Recovery (11a, 11b):** daily off-site backups with a write-only R2 token, restores only by command, every new cluster read-only until
  `lab backup enable`; every secret rotatable by its official method.

## Gaps

Ordered by what a person running this homelab would lose, most first. Each names a proposal and the step that would carry it.

### G1. Kyverno only audits (15b-2 not done)

Pod Security `restricted`, pinned images, allowed registries and the image signatures (`verify-lab-image`, `verify-ci-images`) report but
block nothing. 10f's final review showed the cost: the build pod broke a restricted rule and nothing noticed until a reviewer read it.

The window is small, though: every workload from git already passes the same policies in the pull request's basic check `policy`, Pod
Security Admission enforces `baseline` (privileged, host paths and namespaces, dangerous capabilities) whatever Kyverno says, and the native
admission policies (the build's seccomp, `ci-workflow-arguments`) refuse on their own. What Audit leaves open is what no render shows (pods an
operator makes: Ceph, CloudNativePG, Trivy's scans, the golden path's steps) and the image signatures, which only someone already able to
create pods could get around.

Decision *(user, 2026-11-14)*: production starts in Audit (12b-3) and switches to Enforce (15b-2) after a short window of reading its own
PolicyReports: production runs workloads the sandbox never does (cloudflared, the VPN routers, jellyfin, Ceph's daemons, kube-vip, Renovate's
initContainer), whose reports exist nowhere else, and the `skip` results show which `PolicyException`s are still used and which can go.
Enforcing before 12b-3 would risk refusing those pods on the first deploy. During the window:

- an alert on a new `fail` result in a PolicyReport (today only `PolicyException` changes outside Argo CD alert), so the window does not depend
  on someone reading the reports;
- nothing new is published and nobody outside the household joins org `ci`;
- Enforce comes before step 13 at the latest, and within about two weeks when the reports are clean; it also needs who may create a
  `PolicyException` restricted, the golden path's pods rendered for the policy check (10f's deferred minor) and the first release's signatures
  (lab's image) verified.

*Done 2026-12-01 (12b-3a step 1, `docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md`):* as below, and
Argo CD deploys only the homelab's repositories while `homelab-admins` create no Application in its UI, so an
exception's only paths are git through Argo CD and the admin kubeconfig.

*Changed 2026-11-29 (user):* Enforce from the first production deploy (12b-3a), not after two weeks of Audit: the early
production deploys hold no real data and can be wiped, so a pod Enforce refuses costs an exception and a reinstall.
Fail-closed, except `kube-system`, `kyverno`, `rook-ceph` and `istio-system` (so Kyverno, DNS, Ceph and the mesh recover
by themselves), three admission replicas on three nodes in production, and only Argo CD and admins may create a
`PolicyException`. `verify-lab-image` and `verify-ci-images` stay in Audit until the first release signs. Enforce does
not stop the internet's bots (no inbound port): it limits what a foothold in the cluster can run.

*The alert (done 2026-11-28, `docs/superpowers/specs/2026-11-27-policy-report-alert-design.md`):* `PolicyReportFail`
from kube-state-metrics' copy of the reports, one alert per namespace, top owner, policy and rule, kept firing 15 minutes
so a short-lived pod notifies; `PolicyViolationEvent` from Kyverno's admission events in Loki, for a pod deleted before
any scrape. Every `PolicyException` now applies before its workloads (a sync wave, checked by `scripts/ci-check
policy`), and k3s's own workloads in `kube-system` have theirs. A new exception clears a running workload's alert only
at the next background scan (an hour), and Kyverno's exception webhook fails closed, so an exception's wave holds its
Application while Kyverno is down (accepted).

### G2. The nodes' cluster ports are open to the whole LAN (E3)

`infra/_modules/metal/flake/profiles/k3s-server.nix` opens 2379 and 2380 (etcd), 10250 (the kubelet) and UDP 8472 (flannel's VXLAN) to any
address; only the metrics ports are limited to the nodes and the pod network. etcd and the kubelet require client certificates, but flannel's
VXLAN is neither encrypted nor authenticated: any LAN device that sends to UDP 8472 can inject packets into the pod network as if from a pod,
around the mesh's policies for anything outside it. SSH and the API server (6443) are open to the LAN too, which is how the workstation reaches
them.

Proposal *(Claude's call)*: limit 2379, 2380, 10250 and 8472 to the nodes' addresses (and 10250 to the pod network for the metrics scrape),
like the metrics ports already are; set SSH to keys only explicitly (`PasswordAuthentication` and `KbdInteractiveAuthentication` off: no user
has a password today, which is all that stops it). A small change to `infra/_modules/metal`, proven on the testbed (it gates releases there
anyway). Restricting 6443 and SSH to the workstation needs a fixed admin address: it comes with G6.

*G2's final review (2026-11-26):* the source-address rules stop a device that sends by mistake or casually, not one
that forges a node's address: VXLAN is UDP, so a forged sender still injects blind into the pod network. Only G12
(flannel's traffic encrypted) or G5 (segmentation) closes that.

*Settled 2026-11-24 (`docs/superpowers/specs/2026-11-24-node-ports-design.md`):* also the nodes' IPv6. `network.nix` takes
DHCPv6 and router advertisements (from upstream), so a node can hold a global IPv6 address that only the router's
firewall stands in front of, and `allowedTCPPorts` opened the cluster ports on IPv6 too. Nothing in the cluster uses
IPv6, so the LAN interface drops it *(user, 2026-11-24)*.

### G3. Kanidm on the internet (step 13, E1)

Headscale's OIDC sign-in needs Kanidm reachable from the internet, through the Tunnel. Kanidm is the key to every app, and its admin API shares
the host with its login.

Proposal *(Claude's call)*, all preconditions of publishing it:
- passkeys only for every person (Kanidm's credential policy on the groups: no password, no TOTP-only sign-in); done in 12b-3a
  (`docs/superpowers/specs/2026-12-02-kanidm-passkey-design.md`: `credentialTypeMinimum: passkey` on every homelab group, the sandbox
  included, `IdentityPasskeyPolicy`); `admin` and `idm_admin` keep their passwords and sign in wherever Kanidm answers (the LAN and the tailnet, so still a way
  past the passkeys; to close before Kanidm is published, `docs/superpowers/deferred-minors.md`), and a
  person in no homelab group keeps Kanidm's default (MFA) but reaches no app;
- only the paths Headscale's OIDC flow needs on the public host (a path allow-list at Gateway `public`, as 15f's host allow-list), the rest
  (admin API, account recovery) LAN only;
- alerts on Kanidm's failed sign-ins from Loki, as 15c does for OpenBao;
- a rate limit on its sign-in paths: the Free plan's one rule already covers the whole zone, so either a separate host with its own rule (a
  paid plan) or a limit in Kanidm or at the Gateway;
- whether Cloudflare Access goes in front of it (13 already asks), weighed against signing in twice.

*Changed 2026-11-29 (provisional, user: re-researched and debated with step 13):* the household's Kanidm does not face
the internet at all. A pre-auth flaw is what the LOCK3D/C3RB3R ransomware used on Synology NAS in 2026, through tunnels and
IP allow-lists too, and passkeys do not stop it. Step 13 enrolls devices at home (`auth.<domain>` resolves through
Blocky on the LAN), Headscale's token exchange goes over the WireGuard hub, and away from home a Headscale pre-auth key
enrolls a device. Family and anyone granted access use Tailscale, always on. An outsider who needs one app gets, in
order: Tailscale with an ACL to it; a share-only proxy (immich-public-proxy) or a tested path allow-list on Gateway
`public`; last, Cloudflare Access with a fixed email list in front of the app and Kanidm. 18b's learners get their own
identity (GitHub/Google OIDC, or a second public Kanidm no household app trusts). The list above stays the fallback if
Kanidm must ever be published.

12b-3a *(user, 2026-12-02)*: the tailnet's policy is in git (`infra/production/tailscale`,
`docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md`): members reach the LAN Gateway's VIP (80, 443), Blocky's
(53) and their own devices, nothing else, so one person's device taken over no longer reaches the others'; user and
device approval are on, and the router logs in through its link with no auth key anywhere (an OAuth client limited to
the policy, DNS and settings cannot add a device). "Tailscale with an ACL to it" for an outsider is then a grant of its
own, reviewed like any change.

### G4. The VPS (step 13, E4)

The first machine with a public address, and the WireGuard hub that routes back into the home.

Proposal *(Claude's call)*: SSH reachable only through the tailnet (no public port 22), the VPS's own firewall (nftables) with only WireGuard,
Headscale and DERP/STUN, Headscale ACLs by least privilege, the hub's `AllowedIPs` towards the home limited to the Gateway's VIP (not the whole
LAN), automatic NixOS updates, and the periodic nmap 13 already plans. The VPS holds no secret that opens the cluster.

### G5. The flat home network (E3)

The nodes share the LAN with the family's phones, laptops and IoT devices: a compromised device reaches every node port (G2) and the LAN
Gateway's admin apps (behind Kanidm), and a compromised node reaches every device.

Proposal *(user, 2026-11-14)*: OPNsense is not worth it for the public apps (no inbound port; the Tunnel connects outbound), but it, or a managed
switch with VLANs and OpenWrt, would separate the homelab from the home, filter the nodes' own egress and serve DNS over TLS for the whole LAN.
Recorded in Ideas, decided with the UPS or step 13's hardware.

12b-3a *(user, 2026-12-02)*: the nodes drop every packet to the family network (`192.168.1.0/24`) in their `raw` table
(`docs/superpowers/specs/2026-12-02-family-egress-design.md`): a compromised pod or unprivileged process on a node no longer reaches the
family's devices. The Archer C64 cannot filter by destination subnet, so root on a node, and any other device on the Archer, still can:
segmentation stays the final control, before real production.

The tailnet does not widen it *(12b-3a, 2026-12-02)*: its policy lets a member reach only the Gateway's and Blocky's
VIPs on the LAN, never a node or a family device, and the router accepts no connection itself
(`docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md`).

### G6. The workstation is the strongest admin path (E7)

It holds production's admin kubeconfig (a client certificate valid for a year), the state passphrase (which guards the unseal key and the
R2 credentials), SSH keys and the Cloudflare and GitHub sessions. The 15a scan already found unencrypted Cloudflare state there (listed for
the first deploy).

Proposal *(Claude's call)*: `kubectl` through Kanidm OIDC (short-lived tokens, group-based RBAC, the audit log naming the person), with the
admin certificate kept offline for break-glass; hardware-key 2FA on GitHub, Cloudflare, AWS and the registrar (a checklist in the docs, not
code); the state passphrase out of a plain file (a password manager or `pass`). A step of its own after 12b-3.

### G7. What the in-cluster CI runs (E6)

Org `ci`'s members are trusted, but the build runs their Containerfile with zot's credentials in its environment (10f deferred minor), and any
repository may publish under another repository's name (deferred to 15b-2). Backstage's templates and 18b's learners widen who that is.

Proposal: the two deferred minors before anyone outside the household joins org `ci`; 18b keeps its own design (Ideas: sandboxed runtime,
quotas, its own nodes).

App delivery *(2026-11-19)*: an image in zot now reaches production without a pull request, so zot's writers are its
gate. Only the CI (user `ci`) and `homelab-admins` push; `homelab-editors` lost write. Kargo admits an image to
`production` only after stage `verify` checked `ci-signing`'s signature on it (Kyverno's `verify-ci-images` still only
audits until 15b-2), so an admin's hand-pushed image stops there too, unless a Kargo admin approves Freight for
`production` directly, which skips `verify`. The CI publishes a repository's image only under that repository's own
name, so a new repository in org `ci` cannot publish another app's image under the CI's signature. User `kargo`'s token
(`write:repository` on `ops/releases` only, pushes allowed to it alone) sits in Kargo's pod: a release file is a whole
values file, so taking the token lets one deploy any image and any namespaced object into our delivered apps'
namespaces, but nothing cluster-wide and no other namespace (AppProject `delivered`, *2026-11-20*, after the app delivery
review found it reached cluster-admin under `default`); `verify-ci-images` in Enforce (15b-2) then refuses an unsigned
image at admission. Pods pull our images as zot's read-only `puller`, per namespace.

Backstage-1 *(2026-11-17)*: its template is one more way to create such a repository, open only to `homelab-admins`
(the permission policy, server-side, tested) and limited to `fetch:*`, `publish:gitea`, `catalog:register` and
`debug:log`; its Forgejo user `backstage` can create repositories in org `ci` and read `ops/homelab`, and Forgejo makes
it an admin collaborator of every repository it creates. Its token sits in Backstage's pod (namespace `backstage`, ESO):
a compromised Backstage, or its token taken from the pod, can push to the default branch of every repository its
template made (the blog's included), which the golden path then builds and signs with `ci-signing`. Accepted for now
*(Backstage-1)*: Backstage is LAN only behind Kanidm and its pod holds no other credential worth more; the fix, `lab
infra forgejo sync` dropping `backstage`'s collaborator access on `ci` repositories after creation, is a deferred minor.

### G8. Detection blind spots

- Kanidm's failed sign-ins raise nothing (G3).
- Cloudflare's WAF and rate-limit events stay in Cloudflare (the Free plan has no log push): the dashboard is the only place to look.
- Falco's numbers and events on production are unmeasured (listed for the first deploy).
- Argo CD's repo server once hung 27 minutes on a stalled git fetch with every Application `Unknown` (10f deferred minor): an availability gap.

Proposal: Kanidm's alert with G3; the rest stays as listed.

### G9. Backups an attacker could reach

The R2 token Velero holds is write-only, so a compromised cluster cannot read or delete old backups through it. Whoever holds the account
(G6) can, and R2's object lock is not used.

Proposal *(Claude's call)*: R2 bucket lock rules (retention by age) on the backup bucket, set in `infra/production/backup`, if R2 supports it
on the plan; otherwise accept and rely on G6.

*Measured 2026-11-29 (a spike on a throwaway bucket, Kopia 0.23.1):* the account takes lock rules (Age, by prefix; they
block deletes and overwrites, not new keys; R2 has no S3 Object Lock and no compliance mode, so an account admin removes a
rule). A lock on the whole bucket breaks Kopia: every snapshot fails to delete its session marker. A lock on `p`, `q`
and `kopia.repository` alone keeps snapshots, verify and restore working, resists a token holder's deletes and
overwrites, and survives the deletion of every unlocked blob (`kopia index recover` rebuilt the indexes); but a
simulation of 60 daily backups showed maintenance deleting packs 0-12 days old every day (short-pack compaction), so a
14-day lock would fail Velero's maintenance Job daily. *Decision (user):* the Kopia bucket stays unlocked, and a daily
`rclone sync` fills a second Backblaze B2 bucket locked 14 days (compliance) with a lifecycle of about 45 days. The
sync's key can hide but not delete a version (no `deleteFiles`): a blob gone from the main bucket is hidden on B2 and
the lifecycle prunes it about 45 days later, so the mirror stays bounded while recovery with `rclone copy version_at`
reconstructs any point in the window. Its job reads the main bucket, accepted: a foothold in the cluster already holds
its live data. Cloudflare account takeover stays G6's (passkeys) and a copy outside Cloudflare's (the NAS, real
production). *Done 2026-12-03 (`docs/superpowers/specs/2026-12-03-backup-mirror-design.md`, `system/backup-mirror`): a
free card-less B2 account (its caps locked at the free tier, so no charge or runaway is possible), the bucket, lock,
lifecycle and the restricted key through OpenTofu in `infra/_modules/backup`, the daily CronJob with `BackupMirrorStale`
and `BackupMirrorFailed`.*

### G10. Matrix if it leaves the LAN

LAN only today, federation off. Making it public, or federating, exposes the server-to-server API, media uploads and invites to the internet,
on a server (tuwunel) newer and less audited than the rest.

Proposal: stays LAN only; publishing or federating it is its own step with an allow-list of servers, media size and quota limits, and
sign-in through Kanidm only (as today).

### G11. The nodes themselves, and files from outside

Added 2026-11-15 *(user)*. Falco watches the nodes' syscalls, the audit logs and kube-bench cover the rest, and NixOS keeps
the system declarative in a read-only store, so ClamAV or Wazuh on the nodes would cost more than they find (Wazuh's
manager and indexer alone need several GB). What is left:

- **Patches:** the nodes' kernel and packages come from the node flake's `flake.lock`; check that it is bumped on a
  schedule (Renovate or a recipe) and rolled out with `lab cluster upgrade`, or the nodes age silently.
- **Integrity:** a weekly `nix-store --verify --check-contents` from a systemd service and timer in `infra/_modules/metal`,
  staggered per node with its reads capped (`IOReadBandwidthMax`, 40 MB/s: it reads the whole store, on etcd's disk,
  whose NVMe scheduler `none` ignores the idle I/O class), writing a `.prom` file
  for node-exporter's textfile collector, with alerts on a failure and on no recent success; proven on the testbed.
- **Files from outside:** one shared `clamd` for OpenCloud's uploads, paperless's consume and Transmission's finished
  downloads (CLAUDE.md's Ideas).

*Done 2026-11-27 (`docs/superpowers/specs/2026-11-27-node-patches-design.md`):* the patches and the integrity check.
Renovate bumps the node flake's lock weekly in a pull request of its own (`renovate/lock-file-maintenance-nodes`), a
release rolls it, and each node publishes the age of its nixpkgs: `NodePackagesStale` fires past 14 days *(user,
2026-11-27: vulnerabilities are found and exploited faster with AI)*. The store check runs weekly as planned above
(`NodeStoreVerifyFailed`, `NodeStoreVerifyMissing`). The shared `clamd` is its own step after 12b-3 *(user,
2026-11-27)*, when the apps it scans first run in production.

### G12. What crosses the LAN unencrypted (E3)

Added 2026-11-24 *(user)*, from G2's discussion. A firewall stops a LAN device sending in; it does not stop one listening.
Inside the mesh, pods talk mTLS (HBONE), but what runs outside it crosses the LAN as it is:

- **Ceph**, the most sensitive: OSD to OSD, and every volume's reads and writes from the nodes' kernel RBD client to the
  OSDs (Forgejo's database, OpenBao's raft, every app's data), in msgr2's `crc` mode. Rook encrypts it with
  `network.connections.encryption` (msgr2 `secure`, kernel 5.11 or later: the nodes run 7.0), Ceph's traffic only, so
  the mesh is not encrypted twice (flannel's `wireguard-native` would encrypt everything, the mesh again with it).
- **Metrics** Prometheus scrapes over plain HTTP from the nodes' network: node-exporter 9100, kube-proxy 10249, etcd 2381.
- **DNS**: pods to CoreDNS (outside the mesh) across nodes, and the nodes to the router on UDP/53. Inside a cluster this
  is commonly accepted; the way out is LAN DNS's (DoH/DoT upstream). *Done with LAN DNS (2026-11-28): the nodes resolve
  over strict DoT themselves, pods through the node's resolver, Blocky over DoT/DoH; nothing leaves the house on UDP/53.*
- **Unchecked**: CloudNativePG's operator to the instances' port 8000, and pods on the host network (ceph-csi, kube-vip,
  Falco).

Proposal *(Claude's call, agreed 2026-11-24)*: measure first, on the testbed: `tcpdump` between the nodes lists every
flow that crosses unencrypted, rather than trusting the list above, and write down the reason for each remaining flow
accepted or the fix for it. Before 12b-3: changing how the nodes carry pod traffic later is a migration on a cluster
holding the family's data.

*Revised 2026-11-26 (user), after G2's final review:* flannel's `wireguard-native` backend instead of Ceph's msgr2
encryption (`docs/superpowers/specs/2026-11-26-lan-encryption-design.md`). Ceph runs on the pod network (no host
network), so its OSD traffic and the nodes' RBD client both cross the nodes inside flannel: WireGuard covers them, and
msgr2 on top would encrypt Ceph twice. WireGuard also authenticates every packet with the sending node's key, which
closes what G2's source rules leave open (a LAN device forging a node's address to inject into the pod network), and it
covers the other flows outside the mesh (pods to CoreDNS, CloudNativePG's operator). The mesh's traffic between nodes is
encrypted twice (HBONE inside WireGuard): accepted, since apps' traffic between nodes is small next to Ceph's, and its
cost is measured. Not covered: what runs on the host network (the metrics ports, the nodes to the router's DNS until
LAN DNS). G5 (segmentation) is no duplicate: it decides who reaches the nodes at all, which encryption does not.

*Result (2026-11-27, the testbed):* the capture before and after (`docs/reference/architecture/networking.md`, "What
crosses the LAN") shows pod traffic between the nodes only as UDP 51820, which the nodes accept only from each other
(`NodePorts`); VXLAN's 8472 is gone. Between the nodes' own addresses only TLS remains (etcd 2379/2380, the API 6443,
the kubelet 10250). In clear and accepted: the nodes' DNS to their resolvers (LAN DNS's step), NTP, and in production
the metrics scrape on the host network (9100, 10249, 2381: no secrets). The testbed's bar held on WireGuard; its cost
there (CPU-bound VMs: a third of Ceph's writes, most of a pod-to-pod stream, `docs/installation/testbed.md`) is a
comparison only, the gate being production's `scripts/node-iperf` before and after its reinstall. Production was
reinstalled on it the same day: `node-iperf` 792/876 Mbit/s against VXLAN's 810/898, the node specs (`NodePorts`,
`NodeWireGuard`) passing on the hardware. G12 is done.

## Order

*(Claude's call)*, to debate:

1. Before 12b-3 (the first production deploy), what costs a migration or a rebuild once real data is in, then the small
   steps *(user, 2026-11-26)*: G2 (node ports, done), G12 (what crosses the LAN unencrypted: measured on the testbed,
   flannel's `wireguard-native`, done), G9 with 12b-3's backup bucket (its lock rules before the first real backup),
   G11's patches and store check (done 2026-11-27), G1's alert on new `fail` results (done 2026-11-28), and LAN DNS (done 2026-11-28, `docs/superpowers/specs/2026-11-28-lan-dns-design.md`: Blocky, with
   Tailscale's split DNS: the LAN apps' names resolve nowhere in production yet, and publishing their private address
   in public DNS would leak the LAN's layout and meet routers' rebinding protection).
2. G1 (15b-2 Enforce): moved into 12b-3a, from the first production deploy *(user, 2026-11-29)*, with G9's locked mirror,
   the nodes' egress to the family network blocked, Kanidm's credential policy and Tailscale's ACL in OpenTofu; G6's
   checklist part (passkeys, the state passphrase out of a file) becomes 12b-3c's gate before real data.
3. With step 13: G3 and G4, as preconditions of publishing Kanidm and starting the VPS.
4. After 12b-3: G6 (admin path) as its own step.
5. Ideas: G5 (segmentation: when it comes, it also limits SSH and 6443 to the admin's segment, G6's fixed address, and
   its DNS forwards the homelab's domain to Blocky, so LAN DNS is not redone), G10 (Matrix public).
6. After 12b-3: G11's files from outside (one shared `clamd`), its own step *(user, 2026-11-27)*.

## How it stays current

A step that adds or changes an entry point (a public host, a new account, a new way to run code) updates the table and the gaps in the same
pull request, as a step adds its tests to `test/scopes.yaml`. The 18a docs turn it into a decision record.
