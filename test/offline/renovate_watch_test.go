package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/duongle-steven/homelab/test/internal/scopes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Renovate runs on GitHub Actions (docs/superpowers/specs/2026-12-18-renovate-actions-design.md): the cluster only
// watches its workflow every four hours with lab's image and no credential (GitHub's public API); the chart's Renovate is
// for our own apps (TestRenovateAppsRender)
func TestRenovateWatchRender(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		t.Run("env="+env, func(t *testing.T) {
			all := render.Yq(t, "platform/renovate", env, `[.kind] | join(",")`)
			assert.ElementsMatch(t, []string{"ServiceAccount", "ExternalSecret", "ConfigMap", "CronJob", "CronJob", "PrometheusRule"}, strings.Fields(strings.ReplaceAll(all, "\n", " ")))
			cron := func(expr string) string {
				return render.Yq(t, "platform/renovate", env, `select(.kind == "CronJob" and .metadata.name == "renovate-watch") | `+expr)
			}
			assert.Equal(t, "0 */4 * * *", cron(".spec.schedule"))
			assert.Equal(t, "Asia/Ho_Chi_Minh", cron(".spec.timeZone"))
			assert.Equal(t, "Forbid", cron(".spec.concurrencyPolicy"))
			assert.Equal(t, "renovate watch --repository duongle-steven/homelab --workflow renovate.yaml --max-age 26h",
				cron(`.spec.jobTemplate.spec.template.spec.containers[0].args | join(" ")`))
			assert.Equal(t, "false", cron(".spec.jobTemplate.spec.template.spec.automountServiceAccountToken"))
			assert.Equal(t, `{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]},"readOnlyRootFilesystem":true}`,
				cron(`.spec.jobTemplate.spec.template.spec.containers[0].securityContext | to_entries | sort_by(.key) | from_entries | to_json(0)`))
			rotation := render.Yq(t, "platform/secrets-rotation", env, `select(.kind == "CronJob") | .spec.jobTemplate.spec.template.spec.containers[0].image`)
			assert.Equal(t, rotation, cron(".spec.jobTemplate.spec.template.spec.containers[0].image"), "lab's image, as the rotation runs it")
		})
	}
	dev := render.Yq(t, "platform/renovate", "dev", `select(.kind == "CronJob" and .metadata.name == "renovate-watch") | .spec.jobTemplate.spec.template.spec.containers[0].image`)
	assert.Equal(t, "homelab-lab:dev", dev)
	// The repository follows the seed (a fork watches its own)
	cmd := exec.Command("bash", "-o", "pipefail", "-c", `scripts/render-chart platform/renovate prod --set-string global.seedRepository=https://github.com/other/homelab.git | yq 'select(.metadata.name == "renovate-watch") | .spec.jobTemplate.spec.template.spec.containers[0].args | join(" ")'`)
	cmd.Dir = repo.Root()
	fork, err := cmd.CombinedOutput()
	require.NoError(t, err, string(fork))
	assert.Contains(t, string(fork), "--repository other/homelab ")
}

// RenovateStale: no watch succeeded for 9 hours (two runs missed), or none ever 9 hours after the CronJob's creation;
// RenovateAppsStale the same at 8 days; evaluated by promtool (fixtures/renovate-rule-tests.yaml), annotations aside
func TestRenovateStaleRule(t *testing.T) {
	dir := t.TempDir()
	spec := render.Yq(t, "platform/renovate", "", `select(.kind == "PrometheusRule") | .spec | del(.groups[].rules[].annotations)`)
	require.NotEmpty(t, spec)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(spec), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/renovate-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
	for _, alert := range []string{"RenovateStale", "RenovateAppsStale"} {
		rule := `select(.kind == "PrometheusRule") | .spec.groups[].rules[] | select(.alert == "` + alert + `") | `
		assert.Equal(t, "warning", render.Yq(t, "platform/renovate", "", rule+`.labels.severity`), alert)
		assert.Contains(t, render.Yq(t, "platform/renovate", "", rule+`.annotations.description`), "docs/how-to/operate/renovate.md", alert)
	}
}

// The watch runs in the sandbox with group renovate (its spec RenovateWatch)
func TestRenovateWatchInTheSandbox(t *testing.T) {
	out, err := exec.Command("yq", `.deployGroups.renovate.components | join(",")`, filepath.Join(repo.Root(), "test/scopes.yaml")).CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Equal(t, "platform/renovate", strings.TrimSpace(string(out)))
	out, err = exec.Command("yq", `.. | select(has("path")) | .path`, filepath.Join(repo.Root(), "system/argocd/values-dev.yaml")).CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Contains(t, string(out), "platform/renovate")
}

// Every sandbox group with a component on lab's image from the checkout (homelab-lab:dev) builds it: just dev built it
// only for backup's rotation, and Renovate's watch Job then waited forever on ImagePullBackOff
func TestLabDevImageBuiltForItsGroups(t *testing.T) {
	m, err := scopes.Load()
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(repo.Root(), "justfile"))
	require.NoError(t, err)
	var build string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.Contains(l, "scripts/build-lab-image") && strings.Contains(l, "case ") {
			build = l
		}
	}
	require.NotEmpty(t, build, "justfile: no case line running scripts/build-lab-image")
	for name, g := range m.DeployGroups {
		for _, c := range g.Components {
			values, err := os.ReadFile(filepath.Join(repo.Root(), c, "values-dev.yaml"))
			if err != nil || !strings.Contains(string(values), "homelab-lab:dev") {
				continue
			}
			assert.Contains(t, build, `*" `+name+` "*`, "%s runs homelab-lab:dev: just dev must build it for group %s", c, name)
		}
	}
}
