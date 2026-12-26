package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/require"
)

// Tempo's blocklist poll failing for half an hour alerts, one failed poll does not (promtool on
// fixtures/tempo-rule-tests.yaml)
func TestTempoRuleUnits(t *testing.T) {
	const rule = `select(.kind == "PrometheusRule" and .metadata.name == "tempo")`
	dir := t.TempDir()
	spec := render.Yq(t, "system/tempo", "", rule+` | .spec | del(.groups[].rules[].annotations)`)
	require.NotEmpty(t, spec)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(spec), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/tempo-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}
