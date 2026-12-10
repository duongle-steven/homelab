package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongle-steven/homelab/test/internal/repo"
)

// The secrets module's tofu tests, in a copy of infra/_modules (it calls ../kept-value)
func TestSecretsModuleWeather(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.CopyFS(dir, os.DirFS(filepath.Join(repo.Root(), "infra/_modules"))))
	tofu := func(args ...string) (string, error) {
		cmd := exec.Command("tofu", append([]string{"-chdir=" + filepath.Join(dir, "secrets")}, args...)...)
		cmd.Env = append(os.Environ(), "TF_IN_AUTOMATION=1")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := tofu("init", "-input=false", "-no-color")
	require.NoError(t, err, out)
	out, err = tofu("test", "-no-color")
	require.NoError(t, err, out)
}
