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

// A node that restarts by itself alerts, one an upgrade or a shutdown restarted does not (promtool on
// fixtures/node-reboot-rule-tests.yaml); production only, like the other node alerts
func TestNodeRebootRuleUnits(t *testing.T) {
	const rule = `select(.kind == "PrometheusRule" and .metadata.name == "node-reboot")`
	assert.Empty(t, render.Yq(t, "system/monitoring-system", "dev", rule+` | .metadata.name`), "no node alerts in the sandbox")
	dir := t.TempDir()
	spec := render.Yq(t, "system/monitoring-system", "", rule+` | .spec | del(.groups[].rules[].annotations)`)
	require.NotEmpty(t, spec)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(spec), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/node-reboot-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}

// Rook's rule that predicts a full disk from a deploy's one step is off
func TestCephDiskPredictionOff(t *testing.T) {
	alerts := render.Yq(t, "system/rook-ceph", "", `select(.kind == "PrometheusRule") | .spec.groups[].rules[].alert`)
	assert.Contains(t, alerts, "CephMonDiskspaceLow")
	assert.NotContains(t, alerts, "CephNodeDiskspaceWarning")
}
