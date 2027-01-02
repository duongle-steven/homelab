# Write the docs

This site is built with [Material for MkDocs](https://squidfunk.github.io/mkdocs-material) from `docs/` and
`mkdocs.yml`, and published at the `site_url` in `mkdocs.yml`. Its sections follow [Diátaxis](https://diataxis.fr),
with two set apart by audience; each has one job and links to the others instead of repeating them
(`docs/superpowers/specs/2026-12-16-docs-design.md`):

| Section | For | Holds |
|---|---|---|
| Use the apps (`docs/apps/`) | the household | each app: what it is for, signing in, daily use, phones, its data |
| Use the tools (`docs/tools/`) | admins and editors | signing in, each group's rights, then each tool's common tasks |
| Tutorial (`docs/tutorial/`) | someone learning the homelab | a tour of their own sandbox, one chapter per layer |
| How-to guides (`docs/how-to/`) | whoever runs it | steps: install, operate, extend, troubleshoot |
| Explanation (`docs/explanation/`) | anyone asking why | one page per area, linking its decision records |
| Reference (`docs/reference/`) | anyone looking something up | decision records, generated pages, measurements |

## Local development

To edit and view locally, run:

```sh
just docs
```

Then visit [localhost:8000](http://localhost:8000)

## Decision records

`docs/reference/decisions/` holds one record per decision that holds today ([the index](../../reference/decisions/index.md)).
A change that makes or replaces a decision updates its record in the same pull request: the record describes the
decision in force, and its `Replaces:` line names what it replaced. A spec stays as history.

Each record has, in order, `## Context`, `## Decision`, `## Alternatives considered`, `## Consequences`,
`## What would change it` and `## Sources`; its second paragraph holds `Replaces: ...`. A source is a spec's GitHub link,
`` `CLAUDE.md`, roadmap step <N> ``, or `Upstream's decision records (khuedoan/homelab)`. A new record is listed on the
index under its area and in `mkdocs.yml`'s nav. `TestDecisionRecordsFormat` and `TestDecisionRecordsListed`
(`test/offline`) check all of this.

## Use the tools

Every page in `docs/tools/` but the index has, in order, `## What it is for`, `## Who may do what`,
`## Common tasks`, `## When it breaks` and `## More`, and is in the nav under "Use the tools" (`TestToolPages`). Each
task names the group it needs, as "(editors and admins)". The index's table "What each group may do" has one row per
tool whose last cell names the e2e spec that signs in as each group (`TestToolRightsNameSpecs`): a change to a tool's
rights updates the row and that spec together.

## Tutorial chapters

A chapter is `docs/tutorial/<n>-<slug>.md` with, in order, `## What this layer does`, `## Where it lives`,
`## See it run`, `## Check yourself` and `## Next`. Its "See it run" builds with `just dev --tests '<filter>'`, the
filter its row in `test/offline/tutorial_test.go`'s `tutorialChapters` names; it never relies on another chapter's
groups. Its "why" questions are `??? question "..."` blocks, each linking a decision record.

Every command a reader runs is a snippet file, never typed into the page:

- `docs/tutorial/checks/<n>-<slug>/offline-<k>.sh` runs without a cluster, from the repository root in the dev shell;
  `sandbox-<k>.sh` runs against the sandbox (`KUBECONFIG` set).
- A comment says what it shows; one or more `# expect: <text>` lines name text its output must contain, and it must
  exit 0.
- The page includes it in a `sh` block with `--8<-- "docs/tutorial/checks/<n>-<slug>/offline-1.sh"`.
- A sandbox snippet only reads (no `apply`, `delete`, `exec` and the like: `TestTutorialSandboxChecksRead`); what
  disturbs the sandbox is shown by naming the spec that does it.

`TestTutorialOfflineChecks` runs the offline snippets and `TestTutorialChapters`, `TestTutorialChecksIncluded` check
the pages (`test/offline`); each chapter's spec in `test/e2e/tutorial_test.go` (`Tutorial*`) runs its sandbox
snippets. A new chapter adds its row to `tutorialChapters`, its spec, and its group to `test/scopes.yaml`, so a change
to its sandbox snippets runs that spec.

## Generated pages

The pages under `docs/reference/generated/` are written by `lab docs generate`, never by hand: the alerts (our
components' `PrometheusRule`s and Loki's rules, rendered for production and the sandbox), the secrets
(`cli/internal/rotate/catalog.yaml`), the values of every chart and app, `config.json` (its schema `infra/config.schema.json`), the `just` recipes, the
scripts (each one's header comment: a script without one fails the generator) and the `lab` CLI (cobra's
generator). After changing any of those, regenerate and commit the pages:

```sh
go -C cli run ./cmd/lab docs generate
```

The basic check `docs-generated` (`lab docs check`) fails when a page differs from a fresh run, or when a file there is
no generator's. Each alert of ours needs a `summary` and a `description`: the generator refuses one without.

### Explaining a value

The [pages of values](../../reference/generated/values/index.md) show each value our files set beside the chart's own
default and every environment's, with the comment that explains it. The same check refuses a value that is a choice of
ours without one:

- a number, a switch, a size or a duration;
- a word that picks a behaviour: a key ending in `Policy`, `Mode`, `Strategy`, `Action`, `Access`, `Level` or
  `schedule`;
- a list that is not empty, a text of several lines, each entry of `rawResources`.

Names, images, ports and paths need none, nor do the security settings every workload shares
(`allowPrivilegeEscalation: false` and the like; the opposite does). The rule is
`cli/internal/docsgen/values_rule.go`.

A comment goes directly above its key, at the same indent, or beside the value. One above a block also covers what is
below it, up to six values: write one on `resources:`, not on each limit. Each file answers for itself: an override in
`values-dev.yaml` says why the sandbox differs. Leave a blank line between a file's header and its first key, or the
header becomes that key's reason.

Say why, not what: "holds the old and the new blocklist during a refresh", not "sets the limit to 256Mi". When neither
the specs, the decision records, [the measurements](../../reference/measurements.md) nor the commit that set the value
say why, write what it does and that its size was never measured. Never invent a reason, and never write an open
weakness of a running homelab.

Choices older than the check wait in `cli/internal/docsgen/values_missing.txt`, which only shrinks: explain one and
delete its line (the check says which). `lab docs missing` prints what the list should hold today.

A pull request that only writes comments changes no manifest. `scripts/compare-renders` proves it: paste its last lines
in the pull request, which then needs no sandbox run.

## Deployment

The workflow `docs` (`.github/workflows/docs.yaml`) builds the site and publishes it through GitHub Pages at the
`site_url` in `mkdocs.yml`, on every push to `master` that touches `docs/`, `mkdocs.yml` or `flake.lock`: the site
describes what `master` holds. Pull requests only build it (the basic check `docs`, `mkdocs build --strict`). The site
is outside the homelab, so it stays readable while the cluster is down.
