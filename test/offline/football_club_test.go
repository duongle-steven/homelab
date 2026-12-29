package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const footballClub = "apps/football-club.yaml"

// renderFootballClub renders the app file with extra helm arguments and answers a yq expression
func renderFootballClub(t *testing.T, env, expr string, args ...string) string {
	t.Helper()
	command := append([]string{"-o", "pipefail", "-c", `e=$1; shift; scripts/render-chart ` + footballClub + ` "$0" "$@" | yq -N -r "$e"`, env, expr}, args...)
	cmd := exec.Command("bash", command...)
	cmd.Dir = repo.Root()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

// Its address is a value from outside git (global.footballHost); everything that names the site follows it
func TestFootballClubAddress(t *testing.T) {
	for want, args := range map[string][]string{
		"football-club": nil,
		"other":         {"--set-string", "global.footballHost=other"},
	} {
		host := renderFootballClub(t, "prod", `select(.kind == "HTTPRoute") | .spec.hostnames[]`, args...)
		assert.Regexp(t, "^"+want+`\.[a-z.]+$`, host)
		assert.Equal(t, "https://"+host, renderFootballClub(t, "prod",
			`select(.kind == "Deployment") | .spec.template.spec.containers[0].env[] | select(.name == "PUBLIC_URL") | .value`, args...))
		assert.Equal(t, "https://"+host, renderFootballClub(t, "prod",
			`select(.kind == "Rollout") | .spec.strategy.blueGreen.prePromotionAnalysis.args[] | select(.name == "site-origin") | .value`, args...))
	}
}

func TestFootballClubOnTheRoad(t *testing.T) {
	for env, header := range map[string]string{"prod": "CF-Connecting-IP", "dev": "X-Forwarded-For"} {
		get := func(expr string) string { return renderFootballClub(t, env, expr) }
		rollout := `select(.kind == "Rollout") | .spec | `
		assert.Equal(t, "2 football-club-active football-club-preview true", get(rollout+
			`(.replicas | tostring) + " " + .strategy.blueGreen.activeService + " " + .strategy.blueGreen.previewService + " " + (.progressDeadlineAbort | tostring)`), env)
		assert.Equal(t, "static-site-responds gateway-success-rate", get(rollout+
			`.strategy.blueGreen.prePromotionAnalysis.templates[0].templateName + " " + .strategy.blueGreen.postPromotionAnalysis.templates[0].templateName`), env)
		container := `select(.kind == "Deployment") | .spec.template.spec.containers[0] | `
		assert.Equal(t, header, get(container+`.env[] | select(.name == "CLIENT_IP_HEADER") | .value`), env)
		assert.Equal(t, "football-club-db-app uri", get(container+
			`.env[] | select(.name == "DATABASE_URL") | .valueFrom.secretKeyRef | .name + " " + .key`), env)
		assert.NotEmpty(t, get(container+`.env[] | select(.name == "TIME_ZONE") | .value`), env)
		assert.Equal(t, "/healthz /readyz", get(container+`.livenessProbe.httpGet.path + " " + .readinessProbe.httpGet.path`), env)
		// It listens only once its migrations ran: liveness waits for them, up to the release's own deadline (300 s)
		assert.Equal(t, "/healthz 54 5", get(container+`.startupProbe | .httpGet.path + " " + (.failureThreshold | tostring) + " " + (.periodSeconds | tostring)`), env)
		// The placeholder answers the probes too, as plain files (TestBlogOnTheRoad says why subPath)
		assert.Equal(t, "healthz\nindex.html\nreadyz", get(container+`[.volumeMounts[] | select(.name == "coming-soon") | .subPath] | sort | .[]`), env)
		assert.Contains(t, get(`select(.kind == "ConfigMap" and .metadata.name == "coming-soon") | .data["index.html"]`), `name="homelab-coming-soon"`, env)

		cluster := `select(.kind == "Cluster") | `
		assert.Equal(t, "1 false daily -1", get(cluster+`(.spec.instances | tostring) + " " + (.spec.enablePDB | tostring) + " " + .spec.inheritedMetadata.labels["homelab/backup"] + " " + .metadata.annotations["argocd.argoproj.io/sync-wave"]`), env)
		assert.Equal(t, get(cluster+`.spec.imageName`), renderVelero(t, "platform/backstage", "", cluster+`.spec.imageName`), "the databases move together")
		// Only its own namespace, the Gateway on the app's port, and the operator on the status port
		assert.Equal(t, `[{"from":[{"source":{"namespaces":["football-club"]}}]},{"from":[{"source":{"principals":["cluster.local/ns/istio-system/sa/`+
			map[string]string{"prod": "public", "dev": "gateway"}[env]+`-istio"]}}],"to":[{"operation":{"ports":["8080"]}}]}]`,
			get(`select(.kind == "AuthorizationPolicy" and .metadata.name == "allow") | .spec.rules | @json`), env)
		assert.Equal(t, `[{"to":[{"operation":{"ports":["8000"]}}]}]`,
			get(`select(.kind == "AuthorizationPolicy" and .metadata.name == "allow-cnpg-status") | .spec.rules | @json`), env)
	}
}

// The release file Kargo writes: the app's own image by digest, and no placeholder left over it
func TestFootballClubRelease(t *testing.T) {
	contents := renderFootballClub(t, "prod", `select(.kind == "Stage" and .metadata.name == "production") | .spec.promotionTemplate.spec.steps[] | select(.uses == "file-write") | .config.contents`)
	require.NotEmpty(t, contents)
	release := regexp.MustCompile(`\$\{\{[^}]*Tag[^}]*\}\}@\$\{\{[^}]*\}\}`).ReplaceAllString(contents, "0123abc@sha256:"+strings.Repeat("0", 64))
	release = regexp.MustCompile(`\$\{\{[^}]*\}\}`).ReplaceAllString(release, "registry.example.com/football-club")
	file := filepath.Join(t.TempDir(), "football-club.yaml")
	require.NoError(t, os.WriteFile(file, []byte(release), 0o644))
	pod := renderFootballClub(t, "prod", `select(.kind == "Deployment") | .spec.template.spec | @json`, "-f", file)
	assert.NotContains(t, pod, "coming-soon")
	assert.Contains(t, pod, `"image":"registry.example.com/football-club:0123abc@sha256:`)
	assert.Contains(t, pod, `"readOnlyRootFilesystem":true`)
	assert.Equal(t, "refused", renderFootballClub(t, "prod",
		`select(.kind == "Rollout") | .spec.strategy.blueGreen.prePromotionAnalysis.args[] | select(.name == "coming-soon") | .value`, "-f", file))
}
