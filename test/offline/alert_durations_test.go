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

// The rules that know how long their condition has held give the notification its duration in seconds
// (system/monitoring-system/templates/alertmanager-templates.yaml): the time since the last success, or since
// creation when there never was one, and nothing when they cannot know (fixtures/alert-durations-rule-tests.yaml)
func TestAlertDurations(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for file, rule := range map[string]struct{ chart, name string }{
		"node-patches.yaml":     {"system/monitoring-system", "node-patches"},
		"velero.yaml":           {"system/velero", ""},
		"backup-mirror.yaml":    {"system/backup-mirror", ""},
		"secrets-rotation.yaml": {"platform/secrets-rotation", ""},
	} {
		selector := `select(.kind == "PrometheusRule")`
		if rule.name != "" {
			selector = `select(.kind == "PrometheusRule" and .metadata.name == "` + rule.name + `")`
		}
		spec := render.Yq(t, rule.chart, "", selector+
			` | .spec | .groups[].rules[] |= (.annotations = ((.annotations // {}) | with_entries(select(.key == "duration"))))`)
		require.NotEmpty(t, spec, rule.chart)
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(spec), 0o600))
	}
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/alert-durations-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}
