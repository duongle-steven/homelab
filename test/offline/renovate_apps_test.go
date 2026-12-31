package offline

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Renovate for our own apps (docs/superpowers/specs/2026-12-30-renovate-apps-design.md): nightly on Forgejo's org ci with
// one credential, user renovate's token, no command of a repository's, and the version this repository's own Renovate runs
func TestRenovateAppsRender(t *testing.T) {
	workflow, err := exec.Command("yq", `.jobs.renovate.steps[] | select(.with."renovate-version") | .with."renovate-version"`,
		filepath.Join(repo.Root(), ".github/workflows/renovate.yaml")).CombinedOutput()
	require.NoError(t, err, string(workflow))
	for _, env := range []string{"", "dev"} {
		t.Run("env="+env, func(t *testing.T) {
			cron := func(expr string) string {
				return render.Yq(t, "platform/renovate", env, `select(.kind == "CronJob" and .metadata.name == "renovate-apps") | `+expr)
			}
			pod := ".spec.jobTemplate.spec.template.spec"
			assert.Equal(t, "0 22 * * * Asia/Ho_Chi_Minh Forbid 3300", cron(`[.spec.schedule, .spec.timeZone, .spec.concurrencyPolicy, .spec.jobTemplate.spec.activeDeadlineSeconds] | join(" ")`))
			assert.Equal(t, "ghcr.io/renovatebot/renovate:"+strings.TrimSpace(string(workflow)), cron(pod+".containers[0].image"))
			assert.Equal(t, "renovate-apps false", cron(pod+` | .serviceAccountName + " " + (.automountServiceAccountToken | tostring)`))
			assert.Equal(t, "true 12021 RuntimeDefault", cron(pod+`.securityContext | [.runAsNonRoot, .runAsUser, .seccompProfile.type] | join(" ")`))
			assert.Equal(t, "false ALL", cron(pod+`.containers[0].securityContext | [.allowPrivilegeEscalation, .capabilities.drop[0]] | join(" ")`))
			assert.Equal(t, "RENOVATE_TOKEN forgejo token", cron(pod+`.containers[0].env[] | select(.valueFrom) | [.name, .valueFrom.secretKeyRef.name, .valueFrom.secretKeyRef.key] | join(" ")`))
			assert.Equal(t, "/tmp/renovate/osv-offline", cron(pod+`.containers[0].env[] | select(.name == "OSV_OFFLINE_ROOT_DIR") | .value`), "on the volume")
			assert.Equal(t, "config work", cron(pod+`.volumes | map(.name) | join(" ")`), "no other Secret")
			var config map[string]any
			require.NoError(t, json.Unmarshal([]byte(render.Yq(t, "platform/renovate", env, `select(.kind == "ConfigMap") | .data["config.json"]`)), &config))
			assert.Equal(t, map[string]any{
				"platform": "forgejo", "endpoint": "http://forgejo-http.forgejo:3000", "gitUrl": "endpoint",
				"autodiscover": true, "autodiscoverFilter": []any{"ci/*"}, "onboarding": false, "requireConfig": "required",
				"allowedCommands": []any{}, "exitCodeForErrors": true, "binarySource": "install", "githubTokenWarn": false,
				"gitAuthor": "renovate <renovate@noreply.invalid>", "timezone": "Asia/Ho_Chi_Minh",
			}, config)
			assert.Equal(t, "3000", render.Yq(t, "platform/forgejo", env,
				`select(.kind == "AuthorizationPolicy" and .metadata.name == "allow") | .spec.rules[] | select(.from[0].source.principals[0] == "cluster.local/ns/renovate/sa/renovate-apps") | .to[0].operation.ports | join(" ")`))
		})
	}
}

// A run that cannot read the OSV database succeeds without its security fixes: only its log says so, in Renovate's words
// (45.60's extract-update.js; the spec RenovateApps looks for the same)
func TestRenovateAppsNoVulnerabilityDataRule(t *testing.T) {
	rules := render.Loki(t, "", `select(.kind == "ConfigMap" and .metadata.name == "loki-audit-rules") | .data["renovate-rules.yaml"]`)
	file := filepath.Join(t.TempDir(), "renovate-rules.yaml")
	require.NoError(t, os.WriteFile(file, []byte(rules), 0o600))
	for _, cmd := range [][]string{{"rules", "lint", file}, {"rules", "check", file}} {
		out, err := exec.Command("lokitool", cmd...).CombinedOutput()
		require.NoError(t, err, "lokitool %s: %s", cmd[1], out)
	}
	assert.Contains(t, rules, "alert: RenovateAppsNoVulnerabilityData")
	assert.Contains(t, rules, "{k8s_namespace_name=\"renovate\"} |= `Unable to read vulnerability information`")
}
