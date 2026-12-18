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

// A chart left in charts/ that Chart.yaml no longer declares (a dropped dependency, restored by CI's chart cache from
// an older key) is rendered by Helm all the same: platform/renovate failed every basic check on CI with the removed
// Renovate chart's "A valid .Values.renovate.config entry is required". scripts/render-chart removes it
func TestRenderChartDropsUndeclaredCharts(t *testing.T) {
	tmp := t.TempDir()
	stray := filepath.Join(tmp, "stray")
	require.NoError(t, os.MkdirAll(filepath.Join(stray, "templates"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(stray, "Chart.yaml"), []byte("apiVersion: v2\nname: stray\nversion: 1.0.0\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(stray, "templates", "fail.yaml"), []byte(`{{ fail "an undeclared chart rendered" }}`), 0o644))
	out, err := exec.Command("helm", "package", stray, "-d", tmp).CombinedOutput()
	require.NoError(t, err, string(out))

	charts := filepath.Join(repo.Root(), "platform", "renovate", "charts")
	require.NoError(t, os.MkdirAll(charts, 0o755))
	tgz := filepath.Join(charts, "stray-1.0.0.tgz")
	data, err := os.ReadFile(filepath.Join(tmp, "stray-1.0.0.tgz"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(tgz, data, 0o644))
	t.Cleanup(func() { _ = os.Remove(tgz) })

	cmd := exec.Command(filepath.Join(repo.Root(), "scripts", "render-chart"), "platform/renovate")
	cmd.Dir = repo.Root()
	out, err = cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	assert.NoFileExists(t, tgz)
}
