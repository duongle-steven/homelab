# Docs skeleton and a fork's sandbox (18a-1, delivery PRs 1 and 2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the site its six-section layout (pages moved, old URLs redirected, docs paths in code checked), and
make the sandbox runnable from a fork on any x86_64 Linux with Docker (a preflight and a Requirements page).

**Architecture:** PR 1 moves pages with `git mv`, without rewriting them, into directories that mirror the new
nav. `mkdocs-redirects` keeps each old URL working, and an offline test keeps every docs path named in code real.
PR 2 adds `scripts/sandbox-preflight`, which `just dev` runs first, and a Requirements page that states what the
preflight checks.

**Tech Stack:** MkDocs Material, mkdocs-redirects, Go offline tests (testify), POSIX shell, just.

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md`. Delivery PRs 3 to 6 (reference, explanation/how-to,
Use the tools, tutorial) each get their own plan when they start: each one's split depends on the page-by-page
review that PR does.

## Global Constraints

- Each pull request leaves `mkdocs build --strict` passing and goes into `master` through `scripts/ci-check all`.
- The specs and plans in `docs/superpowers/` are history: never rewrite their links. The docs-path test skips them.
- Never name the household's apps in use, real app URLs, or open weaknesses of the real home in a public file.
- Latest stable, pinned: `mkdocs-redirects` 1.2.3 in Backstage's image (PyPI). The dev shell takes nixpkgs'
  `python3Packages.mkdocs-redirects` (1.2.2 on nixos-26.05; note that pin next to it).
- Environment settings live only in `infra/<env>/cluster/config.json`. The fork's repository is the sandbox's
  `seed_repository`.
- Stage named paths only (never `git add -A`). Commits end with the session's attribution lines.

## Review Focus

1. **An old URL bookmarked or linked from outside**, such as `/how-to-guides/backup-and-restore/`, must still land on
   the page. Task 1's test asserts that every moved path has a redirect to a page that exists.
2. **A docs path in a CLI message** (`cli/internal/...`) shown to a user after the move must name a file that
   exists. Task 1's test scans `cli/`, `scripts/`, `justfile`, `test/scopes.yaml`, `catalog.yaml`, `.github/` and
   `CLAUDE.md`.
3. **`origin` written as SSH (`git@github.com:o/r.git`) or with `.git`** must match a `seed_repository` of
   `https://github.com/o/r`. Task 4's test covers all three forms.
4. **GitHub Actions' `just dev`**: the runner has 16 GB, `origin` set by `actions/checkout`, and
   `HOMELAB_SANDBOX_PROXY=0`. The preflight must pass there. Task 4's test runs it with a runner-like environment;
   Task 5 checks the next sandbox run.
5. **A sandbox that already runs** owns `172.28.0.0/16` through its network `k3d-homelab-dev`. The preflight must
   not count that network as a conflict. Task 4's test covers it.

---

## PR 1: the skeleton

### Task 1: Move the pages into the new layout, with redirects and the docs-path test

**Files:**
- Move (all with `git mv`, content unchanged except relative links):

  | From | To |
  |---|---|
  | `docs/installation/*.md`, `docs/installation/production/*.md` | `docs/how-to/install/` (same names; `production/` kept) |
  | `docs/getting-started/vpn-setup.md` | `docs/how-to/install/vpn-setup.md` |
  | `docs/getting-started/user-onboarding.md` | `docs/how-to/extend/onboard-a-user.md` |
  | `docs/how-to-guides/updating-documentation.md` | `docs/how-to/extend/write-the-docs.md` |
  | `docs/how-to-guides/troubleshooting/pxe-boot.md` | `docs/how-to/troubleshoot/pxe-boot.md` |
  | every other `docs/how-to-guides/*.md` | `docs/how-to/operate/` (same names; PR 4 splits them) |
  | `docs/concepts/*.md` | `docs/explanation/` |

  `docs/apps/` and `docs/reference/` stay.
- Create:
  - `docs/tools/index.md`, `docs/tutorial/index.md`, `docs/explanation/index.md`: a few lines each saying what the
    section is for and who reads it. No "coming soon" lists.
  - `test/offline/docs_paths_test.go`.
- Modify:
  - `mkdocs.yml`: the nav in the spec's order; the plugins `search` and `redirects` with `redirect_maps` (old `.md`
    → new `.md`, one entry per moved file).
  - `flake.nix`: `mkdocs-redirects` in the Python packages, with a comment on the nixpkgs pin.
  - `backstage/Dockerfile`: `mkdocs-redirects==1.2.3` in the same `pip install`.
  - Every non-spec reference to a moved path: `CLAUDE.md`, `cli/**/*.go`, `cli/internal/rotate/catalog.yaml`,
    `test/scopes.yaml`, `scripts/*`, `justfile`, `.github/**`, `README.md`, and the docs' own relative links.

**Interfaces:**
- Produces:
  - the directory layout above, which later plans add pages to;
  - `TestDocsPathsExist` and `TestDocsRedirects`, which later moves must keep passing (a later plan that moves pages raises the count).

- [ ] **Step 1: Write the failing tests** in `test/offline/docs_paths_test.go`

```go
// TestDocsPathsExist: every docs/<path>.md named outside docs/superpowers exists
func TestDocsPathsExist(t *testing.T)
// scans CLAUDE.md, README.md, justfile, test/scopes.yaml, cli/**/*.go and *.yaml, scripts/*, .github/**
// regex `docs/[A-Za-z0-9_./-]+\.md`; skips matches under docs/superpowers/; assert.FileExists per match

// TestDocsRedirects: mkdocs.yml's redirect_maps cover every page moved by this PR
func TestDocsRedirects(t *testing.T)
// assert.Len(redirect_maps, 47): every .md that was under docs/installation, docs/getting-started,
//   docs/how-to-guides and docs/concepts
// for each key: it starts with one of those four directories, and assert.NoFileExists(docs/<key>)
// for each value: assert.FileExists(docs/<value>)
```

`mkdocs.yml` uses `!!python/name` tags. Parse it with `yaml.v3` into a `yaml.Node` and walk to
`plugins[].redirects.redirect_maps`, which ignores unknown tags. Don't unmarshal it into a struct.

- [ ] **Step 2: Run it to see it pass before the move** (the paths exist today) and fail on the redirects (no map)

Run: `go test ./test/offline -run 'TestDocsPathsExist|TestDocsRedirects' -v`
Expected: `TestDocsPathsExist` PASS, `TestDocsRedirects` FAIL (no `redirects` plugin).

- [ ] **Step 3: Move the pages** with `git mv` as in the table. Rewrite the references with one `sed` per old prefix
  over the files listed under Modify, never `docs/superpowers/`. Write `redirect_maps` and the nav.

- [ ] **Step 4: Run the tests and the strict build**

Run: `go test ./test/offline -run 'TestDocsPathsExist|TestDocsRedirects' -v && direnv exec . mkdocs build --strict`
Expected: PASS, and the build reports no warning.

- [ ] **Step 5: Check one redirect in the built site**

Run: `grep -l 'url=../../how-to/operate/backup-and-restore/' site/how-to-guides/backup-and-restore/index.html`
Expected: the file is listed.

- [ ] **Step 6: Commit** the moved files, `mkdocs.yml`, `flake.nix`, `backstage/Dockerfile`, the test and the edited
  references, all by name. Message: `docs: six sections, pages moved with redirects, docs paths checked`.

### Task 2: The known corrections and the roadmap lines

**Files:**
- Modify:
  - `docs/how-to/install/sandbox.md` (the identity section, today's lines 73–98);
  - `docs/reference/architecture/decision-records.md`;
  - `CLAUDE.md` (roadmap step 16, Ideas' step 18).

- [ ] **Step 1: Prove the hand sign-in on the sandbox.** From the main checkout, run `just dev --tests identity`,
  then `ENV=sandbox scripts/onboard-user --reset dev-admin`.
  - Expected: a reset link for `dev-admin`.
  - Ask the user to open it in their browser and enrol a passkey, then run `just dev --tests identity` again.
    Expected: PASS. This proves the tests' stored passkey still signs in beside the person's.
  - If the user is not there, write only what passed, and keep the enrolment as a step the user checks.
  - Run `just dev-stop` when done.

- [ ] **Step 2: Rewrite the identity section** with what Step 1 showed:
  - the tests keep a software passkey in `identity-test-credentials`, which no browser can use;
  - to sign in by hand, run `ENV=sandbox scripts/onboard-user --reset <account>` and enrol your own passkey from the
    link;
  - the "delete the account" recovery stays where it is still true.

  Remove every TOTP and password sentence about the test accounts.

- [ ] **Step 3: Replace `decision-records.md`'s upstream 2022 list** with a short page:
  - the decision records are being consolidated from the specs (delivery PR 3);
  - until then, the specs are in the repository under `docs/superpowers/specs/`, as a link to GitHub. The site
    excludes them.

- [ ] **Step 4: Update the roadmap in `CLAUDE.md`.**
  - Step 16's line gains the spec's scope (outward features optional in `config.json`, LAN-only with its own CA or
    another DNS01 provider, a staging that runs, what still names this repository, DoT the default with a setting
    for networks that block 853).
  - Ideas' step 18 line gains 18a-2 (values reference, before 18b) and the order 18a-1 → 16 → 18a-2 → 18b
    *(user, 2026-12-16)*.
  - It points to the spec.

- [ ] **Step 5: Run the basic checks**

Run: `direnv exec . scripts/ci-check all`
Expected: every check passes.

- [ ] **Step 6: Commit**, then open PR 1 with the spec and this plan in it.
  - No sandbox label: the scope of docs and `flake.nix` selects no spec. Check with `lab test scope --base
    origin/master`.
  - The Dockerfile changes Backstage's image. Its scope selects `backstage`, so run `just dev --tests backstage`
    before the merge ("Run sandbox before merge").

## PR 2: a fork's sandbox

### Task 3: Measure the floors

**Files:** none (the numbers go into Tasks 4 and 5).

- [ ] **Step 1:** Run `just dev --tests smoke`, the core only. Read `docker stats --no-stream` for
  `k3d-homelab-dev-server-0` and `docker system df` after it settles.
  - Expected: the core's memory near `test/scopes.yaml`'s `core: 2700Mi` plus k3s.
  - Expected: the disk the caches and node take.
- [ ] **Step 2:** Set the floors from the numbers, rounded up:
  - **memory:** Docker's `MemTotal` at least 8 GiB (fail); below 12 GiB a warning that only some chapters fit
    at once;
  - **disk:** 30 GiB free on Docker's root directory (fail).

  If Step 1 contradicts these, use the measured numbers and say so in the commit message.
- [ ] **Step 3:** `just dev-stop`.

### Task 4: `scripts/sandbox-preflight`

**Files:**
- Create: `scripts/sandbox-preflight`, `test/offline/sandbox_preflight_test.go`
- Modify: `justfile` (the `dev` recipe runs `scripts/sandbox-preflight` right after `scripts/testbed-guard dev`)

**Interfaces:**
- Produces: `scripts/sandbox-preflight`. It takes no arguments, exits 0 when every check passes, and otherwise
  exits 1 with one line per failed check on stderr, each line saying what to change. Warnings go to stderr with
  exit 0.
- It reads only:
  - `uname -m`;
  - `docker info -f '{{.MemTotal}}'` and `-f '{{.DockerRootDir}}'`;
  - `df -Pk <root>`;
  - `docker network ls` and `docker network inspect`;
  - `git remote get-url origin`;
  - `jq -r .seed_repository infra/sandbox/cluster/config.json`;
  - `getent hosts ghcr.io`;
  - `curl -s -o /dev/null -w '%{http_code}' --max-time 10 https://ghcr.io/v2/`.

  Each is found on `PATH`, so a test can fake it.

- [ ] **Step 1: Write the failing test** `TestSandboxPreflight`. It is table-driven: for each case it writes fake
  `uname`, `docker`, `df`, `git`, `getent` and `curl` scripts into a temp `PATH` dir, runs the script, and asserts the
  exit code and a substring of stderr.

| Case | Fakes | Expect |
|---|---|---|
| all good | x86_64, 16 GiB, 100 GiB free, no other network on 172.28, origin = seed, DNS and HTTPS answer | exit 0, empty stderr |
| arm64 | `uname -m` → `aarch64` | exit 1, `x86_64` |
| docker down | `docker info` exits 1 | exit 1, `Docker` |
| small memory | 6 GiB | exit 1, `8 GiB` |
| medium memory | 10 GiB | exit 0, stderr `12 GiB` |
| small disk | 20 GiB free | exit 1, `30 GiB` |
| subnet taken | network `other` on `172.28.0.0/16` | exit 1, `other` |
| own network | only `k3d-homelab-dev` on it | exit 0 |
| ssh origin | `git@github.com:duongle-steven/homelab.git` | exit 0 |
| `.git` origin | `https://github.com/duongle-steven/homelab.git` | exit 0 |
| fork | origin `https://github.com/someone/homelab` | exit 1, `seed_repository` and `infra/sandbox/cluster/config.json` |
| no DNS | `getent` exits 2 | exit 1, `DNS` |
| no HTTPS | `curl` prints `000` | exit 1, `HTTPS` |
| runner | x86_64, 16 GiB, origin `https://github.com/duongle-steven/homelab` | exit 0 |

- [ ] **Step 2: Run it to verify it fails**

Run: `go test ./test/offline -run TestSandboxPreflight -v`
Expected: FAIL (`scripts/sandbox-preflight` not found).

- [ ] **Step 3: Write `scripts/sandbox-preflight`** (POSIX `sh`, shellcheck-clean).
  - It runs every check and reports every failure, not only the first.
  - It normalises both URLs before comparing: an SSH `git@host:o/r` becomes `https://host/o/r`, a trailing `.git` and
    `/` are dropped, and the host is lowercased.
  - Its header comment names the spec.

- [ ] **Step 4: Run the test and the lint**

Run: `go test ./test/offline -run TestSandboxPreflight -v && direnv exec . scripts/lint`
Expected: PASS.

- [ ] **Step 5: Run it for real**

Run: `scripts/sandbox-preflight; echo $?`
Expected: `0` on this workstation (13.6 GB to Docker, so the 12 GiB warning does not show).

- [ ] **Step 6: Commit** `scripts/sandbox-preflight`, the test and `justfile`.

### Task 5: The Requirements page and the fork's first steps

**Files:**
- Create: `docs/how-to/install/requirements.md`.
- Modify:
  - `mkdocs.yml` (nav: Install → Requirements first);
  - `docs/how-to/install/sandbox.md` (a fork's first steps);
  - `docs/how-to/operate/sandbox-tests.md` (one line: `just dev` runs the preflight first).

- [ ] **Step 1: Write `requirements.md`.**
  - The spec's environment table (WSL2, x86_64 Linux, macOS in a Linux VM, ARM not supported, a large machine),
    exactly as the spec states each status.
  - Nix with flakes, and Docker.
  - The floors from Task 3.
  - The memory per group, taken from `test/scopes.yaml` (core and each group's `memory`), with the note that
    `just dev` warns when a selection passes the budget.
  - The network:
    - outbound HTTPS only;
    - a host whose DNS is intercepted fixes it on the host, and the page shows how to check: `getent hosts ghcr.io`
      and `dig +short ghcr.io`;
    - CGNAT does not matter for the sandbox.
  - WSL's own settings (`.wslconfig` memory, mirrored networking, free space on `C:`).
  - Each preflight message and what to do about it.

- [ ] **Step 2: In `sandbox.md`, add "From a fork"** above the existing build steps:
  1. fork;
  2. clone;
  3. set `seed_repository` in `infra/sandbox/cluster/config.json` to the fork;
  4. commit;
  5. `just dev --tests smoke` (a plain `just dev` on an unchanged branch tests nothing).

- [ ] **Step 3: Run the basic checks**

Run: `direnv exec . scripts/ci-check all`
Expected: every check passes.

- [ ] **Step 4: Prove it on the sandbox**

Run: `just dev --tests smoke`
Expected: the preflight passes silently and the run passes. Then `just dev-stop`.

- [ ] **Step 5: Commit** and open PR 2.
  - Label it `sandbox`: the preflight runs inside GitHub Actions' `just dev`, which the local sandbox cannot prove.
  - Watch that run's preflight output.
