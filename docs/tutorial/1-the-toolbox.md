# 1. The toolbox

## What this layer does

Every later chapter uses the same few tools. Each has one job, and knowing which one to reach for saves a lot of
reading:

| Tool | Its job | Where it lives |
|---|---|---|
| The dev shell | Every tool at the version the repository pins (Go, Helm, OpenTofu, Terragrunt, kubectl, k3d, mkdocs) | `flake.nix`, loaded by `nix develop` or direnv (`.envrc`) |
| `just` | The entry points: build the sandbox, deploy, test, release | `justfile`, and the modules `cli/`, `infra/` and `test/` |
| `lab` | Commands with state and decisions worth tests: rotation, backups, the deploy's guard, the test scope | `cli/` (Go), run as `go -C cli run ./cmd/lab` or `scripts/lab` |
| `scripts/` | Glue: rendering a chart, filling a cache, onboarding a person | one file each, its header comment saying what it does |
| The basic checks | What every pull request must pass, the same on your machine and on GitHub | `scripts/ci-check`, `.github/workflows/checks.yaml` |
| The tests | Offline tests (no cluster) and the sandbox's specs (a cluster), selected by what a change touches | `test/offline`, `test/e2e`, `test/scopes.yaml` |

A rule decides between `just`, `lab` and a script: a recipe is an entry point, a script is glue, and a `lab` command
is anything with state or a decision that needs its own tests (a rotation that resumes, a deploy that refuses a
commit). The docs you are reading are part of the toolbox too: they build with `mkdocs` and are checked like code.

## Where it lives

1. `flake.nix`: the dev shell's packages.
2. `justfile`: read `dev` first, the recipe you run most; `just --list` shows every recipe with its description.
3. `cli/cmd/lab/main.go` and `cli/internal/cli/root.go`: `lab`'s command tree; each command's logic lives in its own
   package under `cli/internal/`.
4. `scripts/ci-check`: the basic checks, one name each; `scripts/ci-check all` runs them all.
5. `test/scopes.yaml`: which sandbox specs a change runs, and which groups the sandbox deploys for them.
6. `mkdocs.yml` and `docs/`: this site.

The references list every one: [`just` recipes](../reference/generated/just.md), [`lab`](../reference/generated/cli/lab.md),
[scripts](../reference/generated/scripts.md).

## See it run

On chapter 0's sandbox (or build it with `just dev --tests 'smoke'`):

```sh
just test e2e --env sandbox --focus Smoke   # one spec, against the running sandbox
scripts/ci-check docs                       # one basic check: the site builds
```

`just dev` itself is the toolbox at work: it runs the Terragrunt units, pushes your commit for Argo CD, asks `lab test
scope` which specs your change can affect, deploys only the groups they need and runs them.

**Writing the docs.** A page is Markdown under `docs/`, listed in `mkdocs.yml`'s nav; `just docs` serves the site
at <http://localhost:8000>. The rules each section follows (a tool page's outline, a tutorial chapter's parts and its
tested snippets, decision records, generated pages) are in [Write the docs](../how-to/extend/write-the-docs.md).

## Check yourself

??? question "Why both `just` and `lab`, and not one of them?"

    `just` gives every task one memorable entry point and runs the system shell; `lab` holds the logic that needs Go's
    tests and client-go. Glue stays a script or a recipe, so `lab` grows only where a test pays. See
    [just and lab](../reference/decisions/just-and-lab.md).

??? question "Why a Nix dev shell instead of installing the tools?"

    Every machine, the CI's included, runs the same versions, pinned in `flake.lock`, and a tool bump is one reviewed
    change. See [Nix dev shell](../reference/decisions/nix-dev-shell.md).

??? question "Why does `just dev` not run every spec?"

    The whole suite takes about an hour and more memory than one sandbox holds; a change runs the specs it can
    affect, and a release runs them all. See [Ginkgo specs with scopes](../reference/decisions/ginkgo-e2e-with-scopes.md).

Without a cluster, from the repository root in the dev shell:

```sh
--8<-- "docs/tutorial/checks/1-the-toolbox/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/1-the-toolbox/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/1-the-toolbox/offline-3.sh"
```

```sh
--8<-- "docs/tutorial/checks/1-the-toolbox/offline-4.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/1-the-toolbox/sandbox-1.sh"
```

## Next

[2. GitOps](2-gitops.md): how the repository becomes the cluster. Adding a command of your own:
[Add a lab command](../how-to/extend/add-a-lab-command.md).
