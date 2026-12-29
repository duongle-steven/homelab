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

// resolve-host.sh: a deploy that names no address keeps the cluster's (passkeys are bound to it), and a refused one is
// not printed (it is kept out of git and logs)
func TestResolveHost(t *testing.T) {
	for name, c := range map[string]struct {
		requested, current, want string
		fails                    bool
	}{
		"nothing yet":                {"", "", "", false},
		"the cluster's is kept":      {"", "team", "team", false},
		"a new one wins":             {"other", "team", "other", false},
		"the first one":              {"team-2", "", "team-2", false},
		"a capital or an underscore": {"Bad_Host", "team", "", true},
		"more than one label":        {"a.b", "", "", true},
		"a hyphen at the end":        {"team-", "", "", true},
		"longer than a label":        {strings.Repeat("a", 64), "", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := exec.Command("sh", repo.Root()+"/infra/_modules/argocd/resolve-host.sh", c.requested, c.current).CombinedOutput()
			if c.fails {
				require.Error(t, err)
				assert.NotContains(t, string(out), c.requested)
				return
			}
			require.NoError(t, err, string(out))
			assert.Equal(t, c.want, strings.TrimSpace(string(out)))
		})
	}
}

// The bootstrap keeps the address on the cluster Secret when it is given none
func TestArgoCDBootstrapKeepsThePrivateHost(t *testing.T) {
	dir, env := fakeBin(t, map[string]string{"kubectl": `case "$*" in
  *"create namespace"*) printf 'apiVersion: v1\nkind: Namespace\nmetadata: {name: argocd}\n' ;;
  *wait*) ;;
  *"get secret"*) echo '{"metadata":{"labels":{"homelab/stage":"all"},"annotations":{"footballHost":"team"}}}' ;;
  *"get application"*) exit 1 ;;
  *apply*) yq -N 'select(.kind == "Secret" and .metadata.name == "in-cluster") | .metadata.annotations.footballHost' >> "$FIXTURES/host" ;;
  *) exit 1 ;;
esac`})
	root, err := filepath.Abs(repo.Root())
	require.NoError(t, err)
	cmd := exec.Command("sh", root+"/infra/_modules/argocd/bootstrap.sh")
	cmd.Env = append(env, "CHART="+root+"/system/argocd", "VALUES=values-dev.yaml", "ENVIRONMENT=dev",
		"REPOSITORY=https://github.com/example/homelab", "BRANCH=sandbox", "KUBECONFIG=/dev/null")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	raw, err := os.ReadFile(filepath.Join(dir, "host"))
	require.NoError(t, err)
	assert.Equal(t, "team", strings.TrimSpace(string(raw)))
}
