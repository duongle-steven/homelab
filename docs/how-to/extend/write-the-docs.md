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

It's running on my other cluster in the [khuedoan/horus](https://github.com/khuedoan/horus) project
(so if the homelab goes down everyone can still read the documentation).

<!-- TODO -->
<!-- This website is running in both my homelab cluster and on my other cluster in the [khuedoan/horus](https://github.com/khuedoan/horus) project (both in `apps/homelab-docs`), -->
<!-- with manual DNS switch over in case I want to rebuild either of them (this is the most cost effective way to do this that I can think of). -->

<!-- You don't have to do this, you can host it on 1 cluster just fine. -->
<!-- But for 0.000000000001% of you who have 2 clusters like me, here's how to switch between them: -->

<!-- - Add the following annotation to the Ingress on the new cluster: `TODO` -->
<!-- - Go to DNS config on Cloudflare dashboard -->
<!-- - Find the TXT record for `homelab.khuedoan.com` and switch the `ownerID` between `homelab` and `horus` -->
<!-- - Wait for the matching CNAME or A record to change -->
<!-- - Check if you can still access the website -->
<!-- - Do what ever you want to do -->
<!-- - (Optional) Switch back to the previous cluster -->
