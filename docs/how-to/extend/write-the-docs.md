# Updating documentation (this website)

This project uses the [Diátaxis](https://diataxis.fr) technical documentation framework.
The website is generated using [Material for MkDocs](https://squidfunk.github.io/mkdocs-material) and can be viewed at [homelab.khuedoan.com](https://homelab.khuedoan.com).

There are 4 main parts:

- [Getting started (tutorials)](https://diataxis.fr/tutorials): learning-oriented
- [Concepts (explanation)](https://diataxis.fr/explanation): understanding-oriented
- [How-to guides](https://diataxis.fr/how-to-guides): goal-oriented
- [Reference](https://diataxis.fr/reference): information-oriented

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

## Generated pages

The pages under `docs/reference/generated/` are written by `lab docs generate`, never by hand: the alerts (our
components' `PrometheusRule`s and Loki's rules, rendered for production and the sandbox), the secrets
(`cli/internal/rotate/catalog.yaml`), `config.json` (its schema `infra/config.schema.json`), the `just` recipes and the
`lab` CLI (cobra's generator). After changing any of those, regenerate and commit the pages:

```sh
go -C cli run ./cmd/lab docs generate
```

The basic check `docs-generated` (`lab docs check`) fails when a page differs from a fresh run, or when a file there is
no generator's. Each alert of ours needs a `summary` and a `description`: the generator refuses one without.

## Deployment

The workflow `docs` (`.github/workflows/docs.yaml`) builds the site and publishes it through GitHub Pages at the
`site_url` in `mkdocs.yml`, on every push to `master` that touches `docs/`, `mkdocs.yml` or `flake.lock`: the site
describes what `master` holds. Pull requests only build it (the basic check `docs`, `mkdocs build --strict`). The site
is outside the homelab, so it stays readable while the cluster is down.
