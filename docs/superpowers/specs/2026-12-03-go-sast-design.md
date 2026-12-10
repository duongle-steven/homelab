# Go SAST: the basic check `code`

## Intent and why

The repository has two Go modules — `cli/` (the `lab` command) and `test/` (the
offline and e2e harness), 278 source files. CI runs `go vet` and the tests on
them (`scripts/ci-check go`), which cover correctness, not security. `cli/` is
the most privileged code in the repository: it talks to the cluster with the
admin kubeconfig, rotates secrets, drives backups and guards `just infra deploy
production`. Nothing today catches a known-vulnerable dependency reached by that
code, or a dangerous code pattern (a shell command built from a string, a weak
cipher, a file written world-readable).

This is the one real gap in the repository's scanning stack. The manifest and
image side is covered (`leaks`, `iac`, `images`, `policy`, `workflows`), the
cluster by kube-bench and kubescape (15d), runtime by Falco (15g) and the Trivy
Operator (15e), the public surface by nuclei (15f). None of them reads the Go
source. This step adds that: a basic check `code` running `govulncheck` and
`gosec`.

External bug-bounty / red-team bundles (e.g. Claude-BugHunter) and
security-tool "awesome lists" were weighed and set aside: they target live
external hosts a tester has authorization for, not a repository's source, and
the homelab's surface is closed (G2). They add nothing at this layer.

## Goals

- A basic check `code`, run on every pull request like the others, that fails on
  a known-vulnerable dependency actually reached **outside the Go standard
  library**, or a gosec finding not explicitly accepted.
- The tools in the dev shell, pinned, so the workstation runs the same check
  before a commit (`scripts/ci-check code`).
- Accepted gosec findings carry a reason in the source, matching the
  repository's existing "accept with a reason" pattern.

## Non-goals

- No SAST for `backstage/` (TypeScript; it already has `tsc` and `yarn lint`).
- No new cluster resource, no sandbox test, no change to `test/scopes.yaml`
  (this is a basic check, not a cluster test).
- No scheduled or external scanning (nuclei already covers the public surface;
  black-box pentest stays an ad-hoc possibility, not a step).
- No separate gosec ignore file; rule-level noise is excluded on the invocation
  (with a reason), and individual correct-by-design findings are accepted inline
  with `//#nosec`.

## Anti-goals

- Not a noisy check: gosec on `test/` would mostly flag test-harness patterns
  (reading fixtures, exec of kubectl) that are not real findings, so it is not
  run there.

## Constraints

- Latest stable of each tool, pinned (repository rule). `nixos-26.05` ships
  gosec 2.26.1 and govulncheck 1.3.0; `nixos-unstable` ships gosec 2.30.0 and
  govulncheck 1.10.0. Take them from `unstable` with a version comment, as
  trivy, kyverno, zizmor and cosign already are; verify the newest at
  implementation.
- The two Go modules are separate (`cli/go.mod`, `test/go.mod`); each tool runs
  per module.

## Approach (chosen)

A new `code` case in `scripts/ci-check`, wired into the `checks` list and the
`.github/workflows/checks.yaml` matrix, exactly like the other basic checks. Two
alternatives were set aside: CodeQL (free for public repos but GitHub-specific
and heavier, a separate workflow and SARIF upload rather than the uniform
`ci-check` model) and semgrep (broader but noisier and another ruleset to curate
than the Go-team-maintained govulncheck plus gosec).

What the check runs, decided here:

- **`govulncheck ./...` on both `cli/` and `test/`.** It reports only
  vulnerabilities whose vulnerable symbol is actually reachable, so it is
  low-noise; deps in both modules are worth it. Run in JSON mode (`-format
  json`), which exits 0 even with findings — a non-zero exit is a real tool
  error and fails the check. A finding fails the check only when its reachable
  vulnerable symbol is **outside the Go standard library**.
  - *Why stdlib is reported but not failed:* the stdlib version is whatever Go
    toolchain `nixpkgs` ships, and Go discloses stdlib CVEs faster than
    `nixpkgs` bumps its `go`. A required check that failed on any reachable
    stdlib vulnerability would block every pull request during that lag, for no
    code fault of ours. Stdlib CVEs in our built binaries are already caught by
    Trivy (the `images` check at build and the Trivy Operator at runtime, 15e),
    which detects the Go version baked into a binary. govulncheck's unique value
    here is the reachability analysis of *our module dependencies*; that is what
    gates. Renovate's weekly `flake.lock` bump keeps `go` current over time.
- **`gosec ./...` on `cli/` only.** That is the privileged code. gosec on the
  test harness is mostly noise and is not run. On an ops CLI whose job is
  reading files and running subprocesses from its own config, the rules
  `G304`/`G703` (file read from a variable), `G204` (subprocess from a
  variable), `G101` (strings that look like secrets — here Secret *names* and
  paths), `G118` (a non-request context, not security) and `G122` (a
  theoretical symlink TOCTOU over our own tree) are noise by design and are
  excluded on the invocation, with the reason in a comment beside the flag. The
  permission rules (`G301`/`G306`) and the rest stay live, so a future
  world-readable secret file or similar real finding still trips the check.

Accepting a finding:

- gosec: an inline `//#nosec G### -- <reason>` at the site (gosec 2.30's tag is
  `#nosec`, so the comment carries the `#`; the invocation sets
  `-nosec-require-rules` and `-nosec-require-justification`, so every suppression
  must name its rule and give a reason), the repository's accept-with-a-reason
  pattern (the current correct-by-design permission
  findings — public generated data written `0644`, an askpass script that must
  be `0700` with its token in the environment — are accepted this way). The
  noisy-by-design rules above are excluded on the invocation rather than
  annotated at dozens of sites. No separate ignore file.
- govulncheck: a reachable, fixed, non-stdlib vulnerability is fixed by bumping
  the dependency (Renovate opens those PRs, which touch `go.mod` and so run this
  check). An unfixable one is handled when it appears, not pre-empted.

The check runs on every pull request, not gated on Go changes (unlike
`backstage`): govulncheck on these small modules is quick, and running it always
means a newly disclosed CVE in an unchanged dependency, or a dependency bump,
both surface. The CI cost is small.

## The parts left to the builder

- The exact dev-shell pins (verify the newest stable of each at implementation).
- Whether `cli/` or `test/` already holds a pattern gosec flags that must be
  accepted with `//nosec` in this same change, so the check passes from the
  first run — found by running the tools once during implementation.
- The precise invocation (working directory per module, any `-exclude-generated`
  or severity flag gosec needs to pass cleanly on `cli/`).
- Wording of the `CLAUDE.md` roadmap and 15a lines, and the `ci.md` entry.
