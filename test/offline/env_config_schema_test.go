package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/require"
)

// Every environment's config.json follows infra/config.schema.json, and a field the schema does not know fails
func TestConfigSchemaCoversEnvironments(t *testing.T) {
	root := repo.Root()
	run := func(files ...string) ([]byte, error) {
		cmd := exec.Command(filepath.Join(root, "scripts", "check-env-config"), append([]string{"--schema-only"}, files...)...)
		cmd.Dir = root
		return cmd.CombinedOutput()
	}
	out, err := run()
	require.NoError(t, err, string(out))

	raw, err := os.ReadFile(filepath.Join(root, "infra", "sandbox", "cluster", "config.json"))
	require.NoError(t, err)
	bad := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(bad, append(raw[:len(raw)-2], []byte(`, "unknown_field": 1}`)...), 0o644))
	out, err = run(bad)
	require.Error(t, err, string(out))
	require.Contains(t, string(out), "unknown_field")
}
