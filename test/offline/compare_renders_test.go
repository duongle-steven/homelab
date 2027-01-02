package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scripts/compare-renders stands in for the sandbox run of a pull request that only writes comments: it must see a
// changed value, and pass a comment
func TestCompareRenders(t *testing.T) {
	t.Parallel()
	clone := filepath.Join(t.TempDir(), "clone")
	run := func(dir, name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	must := func(dir, name string, args ...string) {
		out, err := run(dir, name, args...)
		require.NoError(t, err, out)
	}
	must(repo.Root(), "git", "clone", "-q", "--shared", ".", clone)
	// The script under test is the checkout's, committed or not
	script, err := os.ReadFile(filepath.Join(repo.Root(), "scripts", "compare-renders"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(clone, "scripts", "compare-renders"), script, 0o755))

	out, err := run(clone, "scripts/compare-renders", "HEAD")
	require.NoError(t, err, out)
	assert.Contains(t, out, "nothing to compare")

	must(clone, "sed", "-i", "1i # a comment", "system/egress/values.yaml")
	out, err = run(clone, "scripts/compare-renders", "HEAD")
	require.NoError(t, err, out)
	assert.Contains(t, out, "the same: system/egress")

	must(clone, "git", "checkout", "-q", "--", "system")
	must(clone, "sed", "-i", "s/type: RuntimeDefault/type: Unconfined/", "apps/pairdrop.yaml")
	out, err = run(clone, "scripts/compare-renders", "HEAD")
	require.Error(t, err, out)
	assert.Contains(t, out, "differs: apps/pairdrop.yaml (prod)")

	// The first install's values, which render-chart never loads: nothing proves them
	must(clone, "git", "checkout", "-q", "--", "apps")
	must(clone, "sed", "-i", "$ a zzz: 1", "system/argocd/values-seed.yaml")
	out, err = run(clone, "scripts/compare-renders", "HEAD")
	require.Error(t, err, out)
	assert.Contains(t, out, "not rendered here: system/argocd/values-seed.yaml")
	must(clone, "git", "checkout", "-q", "--", "system")

	// A new file has nothing to be compared with
	must(clone, "git", "checkout", "-q", "--", "apps")
	must(clone, "cp", "apps/pairdrop.yaml", "apps/new.yaml")
	out, err = run(clone, "scripts/compare-renders", "HEAD")
	require.Error(t, err, out)
	assert.Contains(t, out, "only on one side: apps/new.yaml")
}
