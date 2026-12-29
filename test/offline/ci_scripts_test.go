package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// choose-values.sh picks the values file the Argo CD bootstrap applies: the seed on a first install until Argo CD's
// own credential reads ops/homelab's master (Forgejo runs, lab synced the token and pushed), never again once Argo CD
// reads Forgejo, and never because the cluster could not be asked
func TestArgoCDChooseValues(t *testing.T) {
	const forgejo = "http://forgejo-http.forgejo:3000/ops/homelab"
	const seed = "https://github.com/example/homelab"
	const seedValues = `{"values":"values-seed.yaml","environment":"seed","repository":"` + seed + `"}`
	const forgejoValues = `{"values":"values-dev.yaml","environment":"dev","repository":"` + forgejo + `"}`
	for _, c := range []struct {
		name, seed, rootRepo, token, master, want string
		kubectlFails, execFails, fails            bool
	}{
		// A new cluster has no cluster Secret yet (nor namespace argocd): --ignore-not-found answers empty
		{name: "first install, no cluster Secret", seed: "values-seed.yaml", want: seedValues},
		{name: "sandbox: no seed", want: forgejoValues, kubectlFails: true},
		{name: "credential, nothing pushed", seed: "values-seed.yaml", token: "t1", want: seedValues},
		{name: "credential reads master: switch", seed: "values-seed.yaml", rootRepo: seed, token: "t1", master: "t1", want: forgejoValues},
		{name: "wrong credential", seed: "values-seed.yaml", token: "t1", master: "t2", want: seedValues},
		// Review Focus 5: the Secret exists but Forgejo's pod is down
		{name: "Forgejo down", seed: "values-seed.yaml", token: "t1", master: "t1", execFails: true, want: seedValues},
		{name: "switched, Forgejo down: stay", seed: "values-seed.yaml", rootRepo: forgejo, execFails: true, want: forgejoValues},
		{name: "cluster unreachable", seed: "values-seed.yaml", kubectlFails: true, fails: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			kubectl := `case "$*" in
  *"get secret in-cluster"*) echo "$ROOT_REPO" ;;
  *"get secret argocd-repo-forgejo"*) [ -z "$TOKEN" ] || printf '%s' "$TOKEN" | base64 ;;
  *exec*) echo "$*" >> "$FIXTURES/exec-args"; [ -z "$EXEC_FAILS" ] || exit 1; [ -n "$MASTER" ] && [ "$(cat)" = "Authorization: token $MASTER" ] ;;
  *) echo "unexpected kubectl $*" >&2; exit 2 ;;
esac`
			if c.kubectlFails {
				kubectl = `echo "unable to connect" >&2; exit 1`
			}
			dir, env := fakeBin(t, map[string]string{"kubectl": kubectl})
			cmd := exec.Command("sh", repo.Root()+"/infra/_modules/argocd/choose-values.sh")
			cmd.Env = append(env, "ROOT_REPO="+c.rootRepo, "TOKEN="+c.token, "MASTER="+c.master)
			if c.execFails {
				cmd.Env = append(cmd.Env, "EXEC_FAILS=1")
			}
			cmd.Stdin = strings.NewReader(`{"values":"values-dev.yaml","environment":"dev","seed":"` + c.seed + `","repository":"` + forgejo + `","seed_repository":"` + seed + `","kubeconfig":"/dev/null"}`)
			out, err := cmd.CombinedOutput()
			if c.fails {
				require.Error(t, err, string(out))
				return
			}
			require.NoError(t, err, string(out))
			assert.JSONEq(t, c.want, string(out))
			// The token reaches curl as a header on stdin, never as an argument (kubectl's or curl's)
			args, _ := os.ReadFile(filepath.Join(dir, "exec-args"))
			if c.token != "" {
				assert.NotContains(t, string(args), c.token)
			}
		})
	}
}

// just dev tests the checkout: with --revision <sha> (GitHub Actions) too, it refuses uncommitted changes and a revision
// other than HEAD, because the tests and their scope come from the checkout
func TestJustDevRevision(t *testing.T) {
	justfile, err := filepath.Abs(repo.Root() + "/justfile")
	require.NoError(t, err)
	repo := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "file"), []byte("1"), 0o644))
	git("add", "file")
	git("commit", "-q", "-m", "one")
	first := git("rev-parse", "HEAD")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "file"), []byte("2"), 0o644))
	git("commit", "-q", "-am", "two")
	head := git("rev-parse", "HEAD")
	clean := func(revision string) error {
		out, err := exec.Command("just", "--justfile", justfile, "--working-directory", repo, "sandbox-clean", revision).CombinedOutput()
		t.Log(string(out))
		return err
	}
	assert.NoError(t, clean(""), "no revision, clean tree")
	assert.NoError(t, clean(head), "revision is HEAD")
	assert.NoError(t, clean(head[:12]), "short revision of HEAD")
	assert.Error(t, clean(first), "revision is not HEAD")
	assert.Error(t, clean("does-not-exist"), "unknown revision")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "file"), []byte("3"), 0o644))
	assert.Error(t, clean(head), "uncommitted change")
	assert.Error(t, clean(""), "uncommitted change, no revision")
}

// just infra deploy production deploys in one command: the guards, the infrastructure, Forgejo's org ops, the push,
// then the Argo CD bootstrap again (the switch to Forgejo on a first install); --force applies the infrastructure only
func TestJustInfraDeploy(t *testing.T) {
	// The agent holds production's key (scripts/ssh-key-loaded), unless EMPTY_AGENT
	keys, err := os.ReadFile(filepath.Join(repo.Root(), "infra", "production", "metal", "authorized_keys"))
	require.NoError(t, err)
	var key string
	for _, line := range strings.Split(string(keys), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			key = line
		}
	}
	require.NotEmpty(t, key, "production's authorized_keys holds a key")
	stubs := map[string]string{
		"ssh-add": `[ -z "$EMPTY_AGENT" ] || { echo "The agent has no identities." >&2; exit 1; }; echo '` + key + `'`,
		"lab":     `echo "lab $*" >> "$FIXTURES/calls"; [ "$3" != verify ] || [ -z "$VERIFY_FAILS" ] || exit 1; [ "$2" != silence ] || [ -z "$SILENCE_FAILS" ]`,
		// It runs under scripts/with-secrets: a call without its marker would show
		"terragrunt": `[ "$HOMELAB_SECRETS" = production ] || echo "terragrunt without with-secrets" >> "$FIXTURES/calls"; echo "terragrunt $(basename "$PWD") $*${HOMELAB_GITHUB_APP_KEY:+ key=$HOMELAB_GITHUB_APP_KEY}" >> "$FIXTURES/calls"; [ -z "$APPLY_FAILS" ]`,
		"go":         `exit 0`,
		// cf's login, read once before Terragrunt so an expired token refreshes once (scripts/cloudflare-credentials)
		"cf": `echo "cf $*" >> "$FIXTURES/calls"; echo '{"oauth_token":"t"}' > "$FIXTURES/token.json"
echo "{\"authSource\":\"OAuth token from $FIXTURES/token.json\",\"accounts\":[{\"id\":\"a\"}]}"`,
	}
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	require.NoError(t, err)
	commit := "--commit " + strings.TrimSpace(string(head))
	const cf = "cf --quiet auth whoami"
	// The upgrade's alerts are silent from before the apply until the deploy ends, whatever its outcome
	const silence, unsilence = "lab cluster silence start --env production", "lab cluster silence end --env production"
	root, err := filepath.Abs(repo.Root())
	require.NoError(t, err)
	for _, c := range []struct {
		name string
		opts []string
		env  []string
		want []string
	}{
		{"deploy", nil, nil, []string{
			cf,
			"lab infra forgejo verify " + commit,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve",
			"lab secrets reconcile " + commit,
			"lab infra forgejo sync",
			"lab infra forgejo push " + commit,
			"terragrunt argocd apply --non-interactive -- -auto-approve",
			"lab secrets list --due --workstation",
			unsilence,
		}},
		{"--force", []string{"--force"}, nil, []string{
			cf,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve",
			unsilence,
		}},
		{"the apply fails", nil, []string{"APPLY_FAILS=1"}, []string{
			cf,
			"lab infra forgejo verify " + commit,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve",
			unsilence + " --now",
		}},
		// Alertmanager down (or a first install): the deploy goes on
		{"no Alertmanager", []string{"--force"}, []string{"SILENCE_FAILS=1"}, []string{
			cf,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve",
			unsilence,
		}},
		{"guards fail", nil, []string{"VERIFY_FAILS=1"}, []string{cf, "lab infra forgejo verify " + commit}},
		// The nodes' unit needs the agent: an empty one stops the deploy before anything runs
		{"empty SSH agent", nil, []string{"EMPTY_AGENT=1"}, []string{""}},
		// GitHub is down (docs/how-to/operate/deploy-to-forgejo.md): verify checks Forgejo's master before the apply,
		// push says why; the reason's quotes stay out of the shell
		{"break-glass", []string{"--break-glass", `GitHub "outage"; true`}, nil, []string{
			cf,
			"lab infra forgejo verify " + commit + ` --break-glass=GitHub "outage"; true`,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve",
			"lab secrets reconcile " + commit,
			"lab infra forgejo sync",
			"lab infra forgejo push " + commit + ` --break-glass=GitHub "outage"; true`,
			"terragrunt argocd apply --non-interactive -- -auto-approve",
			"lab secrets list --due --workstation",
			unsilence,
		}},
		{"break-glass reason with a dollar sign", []string{"--break-glass", `$HOME is down`}, nil, []string{
			cf,
			"lab infra forgejo verify " + commit + ` --break-glass=$HOME is down`,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve",
			"lab secrets reconcile " + commit,
			"lab infra forgejo sync",
			"lab infra forgejo push " + commit + ` --break-glass=$HOME is down`,
			"terragrunt argocd apply --non-interactive -- -auto-approve",
			"lab secrets list --due --workstation",
			unsilence,
		}},
		{"break-glass with --force", []string{"--force", "--break-glass", "outage"}, nil, []string{""}},
		{"break-glass refused by verify", []string{"--break-glass", "outage"}, []string{"VERIFY_FAILS=1"}, []string{
			cf,
			"lab infra forgejo verify " + commit + " --break-glass=outage",
		}},
		// A relative key path names a file where just runs, not in the unit's directory
		{"relative key path", []string{"--force"}, []string{"HOMELAB_GITHUB_APP_KEY=keys/app.pem"}, []string{
			cf,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve key=" + root + "/keys/app.pem",
			unsilence,
		}},
		{"quoted ~/ key path", []string{"--force"}, []string{"HOMELAB_GITHUB_APP_KEY=~/keys/app.pem", "HOME=/home/someone"}, []string{
			cf,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve key=/home/someone/keys/app.pem",
			unsilence,
		}},
		{"key path with a space", []string{"--force"}, []string{"HOMELAB_GITHUB_APP_KEY=my keys/app.pem"}, []string{
			cf,
			silence,
			"terragrunt production run --all apply --non-interactive -- -auto-approve key=" + root + "/my keys/app.pem",
			unsilence,
		}},
		// Production's values come only from the password manager: no references file, nothing runs
		{"no secrets file", nil, []string{"HOMELAB_SECRETS_FILE=/nonexistent/secrets.env"}, []string{""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, env := fakeBin(t, stubs)
			// A references file read by a stub reader (scripts/with-secrets)
			refs := filepath.Join(dir, "secrets.env")
			require.NoError(t, os.WriteFile(refs, []byte("HOMELAB_STATE_PASSPHRASE=op://Homelab/state-passphrase/password\n"), 0o600))
			reader := filepath.Join(dir, "reader")
			require.NoError(t, os.WriteFile(reader, []byte("#!/bin/sh\necho passphrase\n"), 0o755))
			cmd := exec.Command("just", append(append([]string{"infra", "deploy"}, c.opts...), "production")...)
			cmd.Dir = root
			cmd.Env = append(env, append([]string{"HOMELAB_LAB=" + filepath.Join(dir, "lab"), "HOMELAB_TERRAGRUNT=" + filepath.Join(dir, "terragrunt"),
				"HOMELAB_SECRETS_FILE=" + refs, "HOMELAB_SECRET_READER=" + reader}, c.env...)...)
			out, _ := cmd.CombinedOutput()
			calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
			assert.Equal(t, c.want, strings.Split(strings.TrimSpace(string(calls)), "\n"), string(out))
		})
	}
}

// A signal while Alertmanager is asked, whose failure is only a warning, stops the deploy before it applies anything, and
// ends the silences at once
func TestJustInfraDeployInterrupted(t *testing.T) {
	recipe := readRepoFile(t, "infra/justfile")
	start := strings.Index(recipe, "        unsilence() {")
	end := strings.Index(recipe, "        {{ lab }} cluster silence start")
	require.True(t, start > 0 && end > start, "the recipe's traps")
	for signal, status := range map[string]int{"INT": 130, "TERM": 143, "HUP": 129} {
		script := "set -euo pipefail\n" + strings.ReplaceAll(recipe[start:end], "{{ lab }}", "echo lab") +
			"\nsh -c 'kill -" + signal + " $PPID; exit 1' || echo warning\necho applied\n"
		out, err := exec.Command("bash", "-c", script).Output()
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit, signal)
		assert.Equal(t, status, exit.ExitCode(), signal)
		assert.Equal(t, "lab cluster silence end --env production --now\n", string(out), signal)
	}
}

// The wait for a namespace outlasts the API server's restarts and the VIP moving (a first sync on three nodes): a
// refused connection is retried until its deadline, and only then fails
func TestWaitNamespaceRetries(t *testing.T) {
	for _, module := range []string{"secrets", "openbao"} {
		t.Run(module, func(t *testing.T) {
			script := repo.Root() + "/infra/_modules/" + module + "/wait-namespace.sh"
			dir, env := fakeBin(t, map[string]string{
				"kubectl": `n=$(cat "$FIXTURES/tries" 2>/dev/null || echo 0); n=$((n + 1)); echo "$n" > "$FIXTURES/tries"
[ "$n" -gt 2 ] || { echo "connection refused" >&2; exit 1; }`,
			})
			cmd := exec.Command("sh", script)
			cmd.Env = append(env, "KUBECONFIG=/dev/null", "NAMESPACE=x", "WAIT_INTERVAL=0")
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			tries, _ := os.ReadFile(filepath.Join(dir, "tries"))
			assert.Equal(t, "3\n", string(tries))

			_, env = fakeBin(t, map[string]string{"kubectl": `exit 1`})
			cmd = exec.Command("sh", script)
			cmd.Env = append(env, "KUBECONFIG=/dev/null", "NAMESPACE=x", "WAIT_INTERVAL=0", "WAIT_SECONDS=0")
			out, err = cmd.CombinedOutput()
			require.Error(t, err)
			assert.Contains(t, string(out), "x did not appear")
		})
	}
}

// A first sync on testbed's small nodes renders two charts at a time: every helm at once starved k3s of CPU and memory
// until it lost its leases
func TestTestbedArgoCDLimitsTheFirstSync(t *testing.T) {
	out, err := exec.Command("yq", `.argo-cd.configs.params["reposerver.parallelism.limit"]`, repo.Root()+"/system/argocd/values-testbed.yaml").Output()
	require.NoError(t, err)
	assert.Equal(t, "2", strings.TrimSpace(string(out)))
	// Waiting for those renders outlasts the default 60 s: every Application reported DeadlineExceeded and tried again
	out, err = exec.Command("yq", `.argo-cd.configs.params["controller.repo.server.timeout.seconds"]`, repo.Root()+"/system/argocd/values-testbed.yaml").Output()
	require.NoError(t, err)
	assert.Equal(t, "600", strings.TrimSpace(string(out)))
	// A starved repo server failed its 1 s liveness probe and restarted, losing the renders in progress
	out, err = exec.Command("yq", `.argo-cd.repoServer.livenessProbe.timeoutSeconds`, repo.Root()+"/system/argocd/values-testbed.yaml").Output()
	require.NoError(t, err)
	assert.Equal(t, "10", strings.TrimSpace(string(out)))
	out, err = exec.Command("yq", `.argo-cd.configs.cm["timeout.reconciliation"]`, repo.Root()+"/system/argocd/values-testbed.yaml").Output()
	require.NoError(t, err)
	assert.Equal(t, "600s", strings.TrimSpace(string(out)))
}

// A base that predates scripts/render-chart (the first dev → master release: master was still the fork's start) has no
// images to compare with: every image of the targets is new, so all are scanned rather than the check failing
func TestCheckImagesBaseWithoutRenderChart(t *testing.T) {
	assert.Contains(t, checkImagesAllNew(t, "apps/excalidraw.yaml"), "excalidraw/excalidraw", "the target's image counts as new")
}

// Kargo's Stages name images in its own expressions (${{ vars.image }}), which are no image to scan: Trivy cannot
// parse them and the check failed (apps/blog.yaml, 2026-11-24)
func TestCheckImagesSkipsKargoExpressions(t *testing.T) {
	out := checkImagesAllNew(t, "apps/blog.yaml")
	assert.Contains(t, out, "joseluisq/static-web-server", "the app's own image is still scanned")
	assert.NotContains(t, out, "${{", "a Kargo expression is not an image")
}

// checkImagesAllNew runs check-images with IMAGES_ONLY against a base without scripts/render-chart, where every
// image of the target counts as new, and returns its output
func checkImagesAllNew(t *testing.T, target string) string {
	root, err := filepath.Abs(repo.Root())
	require.NoError(t, err)
	index := filepath.Join(t.TempDir(), "index")
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		// CI's runner has no git identity, which commit-tree needs
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index, "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		require.NoError(t, err, "%v: %s", args, stderr.String())
		return strings.TrimSpace(string(out))
	}
	git("read-tree", "HEAD")
	git("rm", "-q", "--cached", "scripts/render-chart")
	base := git("commit-tree", git("write-tree"), "-m", "the target without scripts/render-chart")
	cmd := exec.Command("sh", root+"/scripts/check-images")
	cmd.Env = append(os.Environ(), "BASE="+base, "TARGETS="+target, "IMAGES_ONLY=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return string(out)
}

// A new pod's first lookups can race ztunnel's DNS proxy (curl: could not resolve host, exit 6): the commit status,
// the pipeline's first step, retries instead of failing the run before its build (the sandbox, 2026-11-19)
func TestCIStatusRetries(t *testing.T) {
	script, err := os.ReadFile(filepath.Join(repo.Root(), "platform", "ci", "files", "status.sh"))
	require.NoError(t, err)
	assert.Contains(t, string(script), "curl -fsS --retry 5 --retry-all-errors")
}

// The golden path tags an image with its commit only once it is signed (files/publish.sh): Kargo's Warehouses watch
// those tags, and an image they found before its signature failed verify's check for good (two release runs). The
// tag gets the build's manifest unchanged, and a tag that names another digest fails the run
func TestCIPublishTagsTheSignedDigest(t *testing.T) {
	script := filepath.Join(repo.Root(), "platform", "ci", "files", "publish.sh")
	run := func(tagged string) (string, string, error) {
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		require.NoError(t, os.Mkdir(bin, 0o755))
		// A registry with one manifest: GET writes it and prints its type, PUT records the tag and the body, HEAD
		// answers the digest under the tag
		fake := `#!/bin/sh
method=GET out= body= url=
while [ $# -gt 0 ]; do
  case "$1" in
    -X) method=$2; shift ;;
    -I) method=HEAD ;;
    -o) out=$2; shift ;;
    --data-binary) body=${2#@}; shift ;;
    -u|-H|-w|--retry) shift ;;
    https://*) url=$1 ;;
  esac
  shift
done
echo "$method $url" >>"$WORK/calls"
case "$method" in
  GET) printf '{"schemaVersion":2}' >"$out"; printf 'application/vnd.oci.image.manifest.v1+json' ;;
  PUT) cp "$body" "$WORK/put" ;;
  HEAD) printf '%s' "$TAGGED" ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(bin, "curl"), []byte(fake), 0o755))
		cmd := exec.Command("sh", script)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "WORK="+dir, "TAGGED="+tagged,
			"DOMAIN=example.org", "IMAGE=blog", "SHA=0123abcd", "DIGEST=sha256:aaaa",
			"REGISTRY_USERNAME=ci", "REGISTRY_PASSWORD=secret")
		out, err := cmd.CombinedOutput()
		calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
		put, _ := os.ReadFile(filepath.Join(dir, "put"))
		return string(out) + string(calls), string(put), err
	}

	out, put, err := run("sha256:aaaa")
	require.NoError(t, err, out)
	assert.Contains(t, out, "GET https://registry.example.org/v2/blog/manifests/sha256:aaaa\n"+
		"PUT https://registry.example.org/v2/blog/manifests/0123abcd\n"+
		"HEAD https://registry.example.org/v2/blog/manifests/0123abcd\n")
	assert.Equal(t, `{"schemaVersion":2}`, put, "the build's manifest, unchanged")

	out, _, err = run("sha256:bbbb")
	assert.Error(t, err)
	assert.Contains(t, out, "not the signed sha256:aaaa")
}
