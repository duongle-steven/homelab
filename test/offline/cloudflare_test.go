package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/require"
)

// The Cloudflare module's edge rules (the rate limit, the check on the WAF's managed rules) plan as intended against a
// mock provider (infra/_modules/cloudflare/tests). A copy runs, so init leaves no lock file or .terraform in the tree
func TestCloudflareEdgeRules(t *testing.T) {
	tofuTest(t, "infra/_modules/cloudflare")
}

// tofuTest runs a module's tofu tests (its tests/*.tftest.hcl, on mock providers) in a copy of the module
func tofuTest(t *testing.T, module string) {
	t.Helper()
	src, err := filepath.Abs(repo.Root() + "/" + module)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.CopyFS(dir, os.DirFS(src)))
	tofu := func(args ...string) (string, error) {
		cmd := exec.Command("tofu", append([]string{"-chdir=" + dir}, args...)...)
		cmd.Env = append(os.Environ(), "TF_IN_AUTOMATION=1")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := tofu("init", "-input=false", "-no-color")
	require.NoError(t, err, out)
	out, err = tofu("test", "-no-color")
	require.NoError(t, err, out)
}
