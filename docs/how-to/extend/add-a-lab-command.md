# Add a lab command

`lab` (`cli/`, Go, cobra) holds the commands with state and decisions worth their own tests: a rotation that resumes
after a crash, a deploy that refuses a commit, the test scope. Before adding one, check it belongs there: an entry
point is a `just` recipe, and glue (call a tool, format its output) is a script in `scripts/`. Why the split:
[just and lab](../../reference/decisions/just-and-lab.md).

## Where the code goes

- **The command:** `cli/internal/cli/<group>.go`, a `new<Group>Cmd() *cobra.Command`, added to the tree in
  `root.go` (`root.AddCommand(...)`) or under an existing group. It parses flags and arguments, then calls the logic.
  Give it a `Short` (one line, shown in `lab --help` and the reference) and a `Long` when it decides something a reader
  should know before running it.
- **The logic:** its own package, `cli/internal/<name>/`, which knows nothing of cobra: the tests call it directly.
  Reuse what exists: `scope.Root()` finds the repository, `env` reads `config.json`, `workload` and `portforward`
  reach the cluster through client-go.
- **A call to an outside API:** a small client on Go's standard library when `lab` needs only a few calls, as
  `cli/internal/state/cloudflare.go` (retries on 429, 5xx and a lost connection, no token in an error). Cloudflare's
  SDK v7 took longer to build than all of `lab`, and the first state credential after a fresh clone waited for it.
- **The tests:** beside the code, `<file>_test.go`, plain `testing` (no assertion library in `cli/`). A command that
  talks to a cluster takes a client-go `kubernetes.Interface` so a test passes a fake.

## Check it

```sh
just cli::test    # go vet and every test, with -race
just cli::check   # test/scopes.yaml's own check, gofmt
go -C cli run ./cmd/lab <your command> --help
```

The basic check `code` also runs govulncheck and gosec on `cli/` ([CI](../operate/ci.md)): a finding that is correct
by design is accepted at its line with `//#nosec G<rule> -- <reason>`.

## Its reference page and its scope

- `go -C cli run ./cmd/lab docs generate` writes the command's page under `docs/reference/generated/cli/`; commit it
  (the basic check `docs-generated` fails otherwise).
- A new package under `cli/internal/` needs a line in `test/scopes.yaml`: in `skip` if nothing in a cluster runs it,
  or in the group of what it changes. Nothing fails without one: a file no entry knows makes `just dev` run the whole
  suite, so check with `go -C cli run ./cmd/lab test scope --base origin/master` before you commit.
- A command a `just` recipe runs is called as `{{ lab }} <command>` in the `justfile`; one a person runs is listed
  where its task is described (How-to or Use the tools).
