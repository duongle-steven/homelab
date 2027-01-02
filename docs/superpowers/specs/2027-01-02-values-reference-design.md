# Values reference (step 18a-2): design

Written 2027-01-02. Step 18a-2 of `docs/superpowers/specs/2026-12-16-docs-design.md`.

## Why

Step 18b's exercises have a learner edit the homelab's values. To do that they must see what a value does, what the
chart would have done, and why this homelab chose otherwise. Today that is spread over 93 values files, and many of the
choices have no comment at all.

## Goals

- One generated page per chart and per app, listing every value this repository sets.
- Every value that is a choice of ours says why, next to the value itself.
- A check that fails when a page is stale or a new choice has no reason.

## Not goals

- A copy of the upstream charts' documentation. Values we do not set are one link away, at the version we run.
- A comment on every line. `port: 80` needs none.
- Changing any value. A value that looks wrong while it is being explained is reported, not changed here.

**What would make it a failure:** comments written only to satisfy the check ("sets the memory limit to 256Mi"), or a
reason that was invented.

## What is there

Measured 2027-01-02 with the rule below, over `system/*/values*.yaml`, `platform/*/values*.yaml` and `apps/*.yaml`:

| | |
|---|---|
| Values set (a list counts as one) | about 1,700 |
| Choices, by the rule below | about 1,000 |
| Choices without a reason | about 540, in some 66 files |

`lab docs generate` (`cli/internal/docsgen`) already writes the pages under `docs/reference/generated/`, and the basic
check `docs-generated` compares them with a fresh run.

## Approaches

- **A generator of our own in `lab docs generate` (chosen, user, 2027-01-02).** It reads the comments already there,
  covers `apps/*.yaml`, and can show the environments side by side. We write and keep the generator.
- **helm-docs.** An existing tool, but it wants every comment rewritten as `# --`, works on chart directories only (our
  apps are values files), and knows nothing of our environments. With `-u` it lists the subcharts' values too:
  kube-prometheus-stack alone is about 1,800 keys against our 210, with a description only where upstream used `# --`.
- **A JSON Schema per chart.** It would also catch a value of the wrong type, but the description would live away from
  the value, and it is the most work.

The user added the chart's default and the link to upstream's values to the first approach, so that what we leave alone
is still findable.

## Design

### The page

`docs/reference/generated/values/<component>.md` for each chart and `values/app-<name>.md` for each app, with an index
page `values/index.md` grouped into system, platform and apps. Only the index is listed by hand in `mkdocs.yml`'s `nav`;
it links the rest. Each page has:

1. The component's name and description (`Chart.yaml`'s annotations; an app's from its own description), and its how-to.
2. The chart and its version, with a link to that version's full values. The index says an app in the catalogue is not
   necessarily one that runs anywhere.
3. One table per block, split below the subchart's own key (`app-template`, `kube-prometheus-stack`), which would
   otherwise hold the whole page. The path is always the full one, so it can be copied into the file:

| Value | Chart's default | Production | Sandbox | Why |
|---|---|---|---|---|
| `app-template.blocky.cacheItems` | not in the chart | `20000` | same | (the comment) |
| `app-template.blocky.lanAddress` | not in the chart | empty | `127.0.0.2` | (both files' comments) |

- **Production** is `values.yaml`. **Sandbox** is `values.yaml`, `values-local.yaml` and `values-dev.yaml` merged as
  Helm merges them (a list replaces a list). **Testbed** is the same with `values-testbed.yaml`.
- A component has a column only for an environment that deploys it (`guard.ReadDeployed`, which the alerts page already
  uses): csi-hostpath has no Production column and rook-ceph no Sandbox one. The testbed's appears only where it also
  differs from production. An app has one file, so one column, "Value".
- A reason in an overlay follows the base file's, marked with its environment.
- `system/argocd/values-seed.yaml` is the bootstrap's: the page names it and does not tabulate it.
- A list of up to five plain items is shown whole. Longer lists, lists of maps, multi-line text and each entry of
  `rawResources` are one row: what it holds in a few words ("23 entries", "script, 40 lines") and a link to the line.
- Templates (`{{ .Values.global.baseDomain }}`) are shown as written. YAML anchors are resolved.

**The chart's default** comes from the pinned chart's own `values.yaml`, nested subcharts included, through the download
cache `scripts/render-chart` uses. A key the chart does not have shows "not in the chart": the wrapper chart's own, or
free-form as app-template's are.

### What counts as a choice

The check asks for a reason only when a value is one of these:

- a number, a switch (`true`/`false`), a size or a duration;
- a word that picks a behaviour, known by its key: one ending in `Policy`, `Mode`, `Strategy`, `Action`, `Access` or
  `Level`, in any case, and `schedule` (`failurePolicy: Fail`, `NTFY_AUTH_DEFAULT_ACCESS: deny-all`);
- a list that is not empty;
- multi-line text, and each entry of `rawResources`.

It never asks for plumbing (`name`, `image`, `repository`, `tag`, `digest`, `port`, `path`, `mountPath`, `kind`,
`accessMode`, `defaultContainerOptionsStrategy`) or for the house's standard security settings
(`allowPrivilegeEscalation: false`, `capabilities: drop [ALL]`, `runAsNonRoot: true`, `seccompProfile: RuntimeDefault`):
the page gives those one shared reason with a link to the policy guide. The opposite of a standard setting is a choice,
and is asked for.

Any other text (a host, a name of a class) is shown on the page and never asked for.

The rule lives in one place, `cli/internal/docsgen/values_rule.go`, as a short table with a test per line.

### What a comment covers

A comment explains its own key. It also explains what is below it when that block holds at most six values: a comment
on `resources:` covers the requests and limits. A comment on a block of forty explains the block, not each choice in it.

Each file answers for itself: an override in `values-dev.yaml` that is a choice says why the sandbox differs, whatever
`values.yaml` says.

Six holds on ten files read one by one (2027-01-02): the eight commented blocks of four to six values there are explained
by their comment; of the five larger ones (7 to 14: `blocky`, Loki's ruler, Kyverno's admission controller, the signed
images, Ceph's drivers) none is.

### The list of what is missing

`cli/internal/docsgen/values_missing.txt` holds today's unexplained choices, one `file path` per line. The check fails
when:

- a choice has no reason and is not in the list, so new values are explained from the first pull request on;
- a line of the list has its reason or is gone, so the list only shrinks.

The last pull request deletes the file and the code that reads it.

### Writing the reasons

The reason comes from what the repository already knows: the design specs, the decision records,
`docs/reference/measurements.md`, the commit that set the value. Where nothing says why, the comment says what the value
does and that its size was never measured, rather than inventing a reason. Comments follow the files' present style, and
never state an open weakness of a running home, or which apps one runs.

Each pull request that only writes comments proves it with a script from pull request 1, `scripts/compare-renders`:
every render, in every environment, is identical before and after. That proof stands in for the sandbox run its files
would select (`system/egress` and `system/argocd` select the whole suite), and the next release candidate runs
everything anyway.

### Renovate

A bump changes the chart's version and sometimes its defaults, so its page goes stale and `docs-generated` would fail on
every chart pull request. `scripts/renovate-post-upgrade` therefore also regenerates the pages:

- with a new flag, `lab docs generate --only values,alerts`: the two that are read from charts. The whole command needs
  `just`, which Renovate's image lacks;
- with Go installed the way Helm is, at the version `cli/go.mod` names;
- with the pages added to `renovate.json5`'s `fileFilters`, or Renovate would not commit them.

It stays limited to `system/**` and `platform/**`. Image versions are left off the pages, wherever they are written, so
a bump of an app's image changes none; app-template's own version is pinned in `system/argocd`, which is covered.

It runs `lab crds generate` in the same place, which closes the deferred minor of step 10d on Actions.

## Delivery

One pull request each, in this order:

1. The generator, the rule, the check, the list, `scripts/compare-renders`, Renovate's hook, and the guide
   (`docs/how-to/extend/write-the-docs.md`, "Generated pages").
2. The reasons for the network and the edge: blocky, istio-system, egress, cert-manager, external-dns, cloudflared.
3. Storage, data and secrets: rook-ceph, velero, backup-mirror, openbao, external-secrets, cloudnative-pg, zot.
4. Observability and security: monitoring-system, loki, tempo, opentelemetry, grafana, kyverno, falco, trivy-operator.
5. Delivery and the portals: argocd, argo-rollouts, kargo, argo-workflows, argo-events, ci, forgejo, backstage.
6. The apps and whatever is left; the list goes.
7. The other deferred minors due with 18a-2 (`docs/superpowers/deferred-minors.md`).

Pull request 1 runs the sandbox only for what its scope selects. Pull requests 2 to 6 change no render and run none.

## Claude's calls, to check

- Apps get pages too, under the catalogue's note.
- An environment's column appears only where it deploys the component, the testbed's only where it also differs.
- Words are asked for by their key's ending, not all text: a rule anyone can predict, which may miss an odd one.
- Comment-only pull requests skip the sandbox on the proof of identical renders.
- Pages are committed, like the other generated ones, rather than built with the site: a pull request then shows what
  its values change on the page.
- The limit of six values under one comment.
- Image versions are left off the pages.

## Left to the builder

- The wording of the index and of the shared reasons.
- How the link to upstream's values is made for each kind of chart source. Where a source has no stable address for a
  version, the page links the chart's home page and says so.
- Whether the generator reads the charts itself or through `scripts/render-chart`'s cache functions.
