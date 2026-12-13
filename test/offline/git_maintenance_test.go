package offline

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Git 2.52 and later start a detached `git maintenance run --auto` after every commit, gc.auto=0 or not: in the tests'
// temporary repositories it outlived the test and raced go test's cleanup (".git/objects/pack: directory not empty")
// or a read ("bad object"), twice on 2026-12-13. scripts/no-git-maintenance runs a command with maintenance.auto off,
// keeping any GIT_CONFIG_* already set, and the test runners go through it
func TestNoGitMaintenance(t *testing.T) {
	script := repo.Root() + "/scripts/no-git-maintenance"
	get := func(env []string, key string) string {
		cmd := exec.Command(script, "git", "config", "--get", key)
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.Output()
		require.NoError(t, err, key)
		return strings.TrimSpace(string(out))
	}
	assert.Equal(t, "false", get(nil, "maintenance.auto"))
	kept := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=homelab.test", "GIT_CONFIG_VALUE_0=kept"}
	assert.Equal(t, "false", get(kept, "maintenance.auto"))
	assert.Equal(t, "kept", get(kept, "homelab.test"), "a GIT_CONFIG_* set before is kept")

	for file, want := range map[string]string{
		"scripts/ci-check": "../scripts/no-git-maintenance go test",
		"cli/justfile":     "../scripts/no-git-maintenance go test",
	} {
		raw, err := os.ReadFile(repo.Root() + "/" + file) //#nosec G304 -- a file of the repository
		require.NoError(t, err)
		assert.Contains(t, string(raw), want, "%s runs go test without it", file)
	}
}
