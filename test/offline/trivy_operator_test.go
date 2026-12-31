package offline

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderTrivyOperator renders system/trivy-operator for env ("" or dev) and runs a yq expression on it
func renderTrivyOperator(t *testing.T, env, expr string) string {
	t.Helper()
	return render.Yq(t, "system/trivy-operator", env, expr)
}

// docs/superpowers/specs/2026-10-29-supply-chain-design.md: only the scans nothing else covers, every finding reported
// (fixed or not), acceptances with a reason and an expiry, the alerts
func TestTrivyOperatorRender(t *testing.T) {
	for _, e := range []string{"", "testbed", "dev"} {
		t.Run("env="+e, func(t *testing.T) {
			config := `select(.kind == "ConfigMap" and .metadata.name == "trivy-operator-config") | .data`
			for key, want := range map[string]string{
				"OPERATOR_VULNERABILITY_SCANNER_ENABLED": "true", "OPERATOR_EXPOSED_SECRET_SCANNER_ENABLED": "true",
				"OPERATOR_CONFIG_AUDIT_SCANNER_ENABLED": "false", "OPERATOR_RBAC_ASSESSMENT_SCANNER_ENABLED": "false",
				"OPERATOR_INFRA_ASSESSMENT_SCANNER_ENABLED": "false", "OPERATOR_CLUSTER_COMPLIANCE_ENABLED": "false",
				"OPERATOR_SBOM_GENERATION_ENABLED": "false", "OPERATOR_METRICS_VULN_ID_ENABLED": "true",
				"OPERATOR_BUILT_IN_TRIVY_SERVER": "true",
			} {
				assert.Equal(t, want, renderTrivyOperator(t, e, config+` | .["`+key+`"]`), key)
			}
			trivy := `select(.kind == "ConfigMap" and .metadata.name == "trivy-operator-trivy-config") | .data`
			assert.NotEqual(t, "true", renderTrivyOperator(t, e, trivy+` | .["trivy.ignoreUnfixed"]`), "unfixed findings are reported too")
			assert.Equal(t, "HIGH,CRITICAL", renderTrivyOperator(t, e, trivy+` | .["trivy.severity"]`))
			// The server's database on its own volume (TestTrivyServerDatabaseOnAVolume), nothing else
			assert.Equal(t, "data", renderTrivyOperator(t, e, `select(.kind == "PersistentVolumeClaim" or .kind == "StatefulSet") | .spec.volumeClaimTemplates[]?.metadata.name`))

			// The operator reads Trivy's settings (the ignore file among them) and its own (trivy-operator: the scan
			// Jobs' volumes among them) only at start, and the chart's checksum covers only trivy-operator-config: the pod
			// carries both others' hash, so a change restarts it
			operator := `select(.kind == "ConfigMap" and .metadata.name == "trivy-operator") | .data`
			data := renderTrivyOperator(t, e, trivy+` | sort_keys(.) | to_json(0)`) + "\n" +
				renderTrivyOperator(t, e, operator+` | sort_keys(.) | to_json(0)`)
			want := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))[:16]
			assert.Equal(t, want, renderTrivyOperator(t, e, `select(.kind == "Deployment") | .spec.template.metadata.annotations["homelab/trivy-config"]`),
				"podAnnotations homelab/trivy-config in values%s.yaml", map[string]string{"": "", "testbed": "-local", "dev": "-dev"}[e])

			// Both databases from ghcr.io, like Trivy's image (the chart's Java DB default is mirror.gcr.io)
			assert.Equal(t, "ghcr.io/aquasecurity/trivy-db", renderTrivyOperator(t, e, trivy+` | .["trivy.dbRepository"]`))
			assert.Equal(t, "ghcr.io/aquasecurity/trivy-java-db", renderTrivyOperator(t, e, trivy+` | .["trivy.javaDbRepository"]`))

			// Every acceptance (Trivy's .trivyignore.yaml, as 15a's): a statement and an expiry still to come
			assert.Equal(t, ".trivyignore.yaml", renderTrivyOperator(t, e, trivy+` | .["trivy.ignoreFileName"]`))
			ignore := trivy + ` | .["trivy.ignoreFile"] | from_yaml | .vulnerabilities // [] | .[]`
			for _, entry := range strings.Fields(renderTrivyOperator(t, e, ignore+` | .id + "|" + (.expired_at // "") + "|" + ((.statement // "") | length | tostring)`)) {
				parts := strings.Split(entry, "|")
				// Helm renders the file with toYaml, so the date is a string, which Trivy reads only as RFC 3339 (a bare date
				// stops every scan Job)
				at, err := time.Parse(time.RFC3339, parts[1])
				if assert.NoError(t, err, "%s has no expired_at", parts[0]) {
					assert.True(t, at.After(time.Now()), "%s expired", parts[0])
				}
				assert.NotEqual(t, "0", parts[2], "%s has no statement", parts[0])
			}
			// The basic check images accepts a CVE only in an image the cluster runs, so the operator accepts it too:
			// otherwise the cluster alerts on what the pull request accepted (step 10f's argo-events)
			accepted := strings.Fields(renderTrivyOperator(t, e, ignore+` | .id`))
			cmd := exec.Command("yq", "-N", ".vulnerabilities[].id", ".trivyignore.yaml")
			cmd.Dir = repo.Root()
			ids, err := cmd.Output()
			require.NoError(t, err)
			for _, id := range strings.Fields(string(ids)) {
				assert.Contains(t, accepted, id, "%s is accepted in .trivyignore.yaml but not by the operator (values.yaml)", id)
			}

			rule := func(name, field string) string {
				return renderTrivyOperator(t, e, `select(.kind == "PrometheusRule") | .spec.groups[].rules[] | select(.alert == "`+name+`") | `+field)
			}
			for _, name := range []string{"ImageCriticalVulnerability", "ImageCriticalVulnerabilityUnfixed", "OwnImageHighVulnerability", "ImageExposedSecret"} {
				assert.Equal(t, "1h", rule(name, ".for"), name)
				assert.Equal(t, "warning", rule(name, ".labels.severity"), name)
				assert.Equal(t, "trivy", rule(name, ".labels.source"), name)
				assert.Contains(t, rule(name, ".expr"), "by (namespace, resource_kind, resource_name, image_repository)", name)
				// A bump leaves the old ReplicaSet at 0 replicas with its report: it must not keep the alert firing
				assert.Contains(t, rule(name, ".expr"), idleReplicaSets, name)
			}
			fixed, unfixed := rule("ImageCriticalVulnerability", ".expr"), rule("ImageCriticalVulnerabilityUnfixed", ".expr")
			assert.Contains(t, fixed, `trivy_vulnerability_id{severity="Critical", fixed_version!=""}`)
			assert.Contains(t, unfixed, `trivy_vulnerability_id{severity="Critical", fixed_version=""}`)
			assert.Equal(t, strings.Replace(fixed, `fixed_version!=""`, `fixed_version=""`, 1), unfixed, "the two differ only in the fix")
			assert.Contains(t, rule("ImageExposedSecret", ".expr"), "trivy_image_exposedsecrets")
			// A scan that fails (OOM, timeout, an image it cannot pull) leaves no report, so no finding: that alerts too
			missing := rule("ImageScanMissing", ".expr")
			assert.Equal(t, "null", rule("ImageScanMissing", ".for"), "counted from the series' history, not by a for")
			assert.Equal(t, "warning", rule("ImageScanMissing", ".labels.severity"))
			for _, kind := range []string{"kube_replicaset_spec_replicas", "kube_statefulset_replicas", "kube_daemonset_status_desired_number_scheduled"} {
				// Optionally narrowed by a selector (the sandbox's nodeImportedNamespaces)
				assert.Regexp(t, regexp.QuoteMeta(kind)+`(\{[^}]*\})? > 0`, missing)
			}
			assert.Contains(t, missing, "unless on (namespace, resource_name) trivy_image_vulnerabilities")
		})
	}
	// The sandbox: two scans at a time (one queued about 90 minutes of scans behind the suite's 45-minute wait, 12b-2),
	// with limits; the testbed keeps one (values-local.yaml)
	assert.Equal(t, "1", renderTrivyOperator(t, "testbed", `select(.kind == "ConfigMap" and .metadata.name == "trivy-operator-config") | .data["OPERATOR_CONCURRENT_SCAN_JOBS_LIMIT"]`))
	assert.Equal(t, "2", renderTrivyOperator(t, "dev", `select(.kind == "ConfigMap" and .metadata.name == "trivy-operator-config") | .data["OPERATOR_CONCURRENT_SCAN_JOBS_LIMIT"]`))
	assert.NotEmpty(t, renderTrivyOperator(t, "dev", `select(.kind == "ConfigMap" and .metadata.name == "trivy-operator-trivy-config") | .data["trivy.resources.limits.memory"]`))
	// Images imported on the sandbox's node (Backstage's) have no registry to pull from: the operator skips their
	// namespaces and ImageScanMissing ignores the same ones. Production pulls every image, so it skips none
	exclude := `select(.kind == "Deployment") | .spec.template.spec.containers[].env[] | select(.name == "OPERATOR_EXCLUDE_NAMESPACES") | .value`
	missing := `select(.kind == "PrometheusRule") | .spec.groups[].rules[] | select(.alert == "ImageScanMissing") | .expr`
	assert.Equal(t, "backstage", renderTrivyOperator(t, "dev", exclude))
	for _, kind := range []string{"kube_replicaset_spec_replicas", "kube_statefulset_replicas", "kube_daemonset_status_desired_number_scheduled"} {
		assert.Contains(t, renderTrivyOperator(t, "dev", missing), kind+`{namespace!~"backstage"} > 0`)
	}
	assert.Empty(t, renderTrivyOperator(t, "production", exclude))
	assert.NotContains(t, renderTrivyOperator(t, "production", missing), "namespace!~")
}

// ImageScanMissing counts how long a running workload has had no report from its last report, or its creation, so a
// Prometheus restart does not start it again; our own images alert on HIGH (fixtures/trivy-rule-tests.yaml)
func TestTrivyOperatorRules(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(renderTrivyOperator(t, "", `select(.kind == "PrometheusRule") | .spec`)), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/trivy-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}

// idleReplicaSets drops the reports of ReplicaSets a rollout left at 0 replicas (kept as the Deployment's history)
const idleReplicaSets = `unless on (namespace, resource_name) label_replace(kube_replicaset_spec_replicas == 0, "resource_name", "$1", "replicaset", "(.+)")`

// scripts/trivy-config-hash computes what TestTrivyOperatorRender checks, so Renovate's pull requests carry it
// (renovate.json5's postUpgradeTasks): it prints each values file's own hash, and writing changes nothing on a clean tree
func TestTrivyConfigHashScript(t *testing.T) {
	out, err := exec.Command(filepath.Join(repo.Root(), "scripts/trivy-config-hash")).CombinedOutput()
	require.NoError(t, err, string(out))
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		file, hash, _ := strings.Cut(line, " ")
		want, err := exec.Command("yq", `.trivy-operator.podAnnotations["homelab/trivy-config"]`, filepath.Join(repo.Root(), file)).CombinedOutput()
		require.NoError(t, err, string(want))
		assert.Equal(t, strings.TrimSpace(string(want)), hash, file)
	}
	assert.Len(t, strings.Split(strings.TrimSpace(string(out)), "\n"), 3)
	dir := t.TempDir()
	for _, f := range []string{"values.yaml", "values-local.yaml", "values-dev.yaml"} {
		b, err := os.ReadFile(filepath.Join(repo.Root(), "system/trivy-operator", f))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, f), b, 0o600))
	}
	out, err = exec.Command(filepath.Join(repo.Root(), "scripts/trivy-config-hash"), "--write").CombinedOutput()
	require.NoError(t, err, string(out))
	for _, f := range []string{"values.yaml", "values-local.yaml", "values-dev.yaml"} {
		before, _ := os.ReadFile(filepath.Join(dir, f))
		after, _ := os.ReadFile(filepath.Join(repo.Root(), "system/trivy-operator", f))
		assert.Equal(t, string(before), string(after), "%s changed on a clean tree", f)
	}
}
