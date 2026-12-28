package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A replica of forgejo-db that stopped following its primary alerts, and never fills the primary's volume with WAL
// (production, 2026-12-28). promtool runs the rule on fixtures/forgejo-db-rule-tests.yaml
func TestForgejoDatabaseRule(t *testing.T) {
	limit := `select(.kind == "Cluster" and .metadata.name == "forgejo-db") | .spec.postgresql.parameters.max_slot_wal_keep_size`
	rule := `select(.kind == "PrometheusRule" and .metadata.name == "forgejo-db")`
	assert.Equal(t, "4GB", render.Yq(t, "platform/forgejo", "", limit))
	assert.Empty(t, render.Yq(t, "platform/forgejo", "dev", rule+` | .metadata.name`), "one instance has no replica")
	for _, env := range []string{"", "dev"} {
		assert.Equal(t, "metrics", render.Yq(t, "platform/forgejo", env, `select(.kind == "PodMonitor") | .spec.podMetricsEndpoints[].port`), env)
	}

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(render.Yq(t, "platform/forgejo", "", rule+` | .spec`)), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/forgejo-db-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}
