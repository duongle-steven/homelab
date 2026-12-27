package offline

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/require"
)

// Every PrometheusRule a chart of ours writes passes promtool check rules, its annotations' templates included, as
// prometheus-operator's webhook checks them: Tempo's once called a function Prometheus does not have, its own test left
// the annotations out, and the operator refused the rule (2026-12-27)
func TestPrometheusRulesAreValid(t *testing.T) {
	root := repo.Root()
	charts := map[string]bool{}
	for _, layer := range []string{"system", "platform"} {
		files, err := filepath.Glob(filepath.Join(root, layer, "*/templates/*.yaml"))
		require.NoError(t, err)
		for _, f := range files {
			data, err := os.ReadFile(f)
			require.NoError(t, err)
			if strings.Contains(string(data), "\nkind: PrometheusRule\n") {
				charts[layer+"/"+filepath.Base(filepath.Dir(filepath.Dir(f)))] = true
			}
		}
	}
	require.Contains(t, charts, "system/tempo", "the search for the charts' rules is broken")
	for chart := range charts {
		for _, env := range []string{"", "dev"} {
			t.Run(chart+"/"+env, func(t *testing.T) {
				t.Parallel()
				specs := render.Yq(t, chart, env, `select(.kind == "PrometheusRule") | .spec | @json`)
				// One rule object a line
				for i, spec := range strings.Split(specs, "\n") {
					// A rule only production has
					if strings.TrimSpace(spec) == "" {
						continue
					}
					file := filepath.Join(t.TempDir(), fmt.Sprintf("rules-%d.yaml", i))
					require.NoError(t, os.WriteFile(file, []byte(spec), 0o600))
					out, err := exec.Command("promtool", "check", "rules", file).CombinedOutput()
					require.NoError(t, err, "promtool check rules:\n%s", out)
				}
			})
		}
	}
}
