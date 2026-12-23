package offline

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// platform/backstage (Backstage-1, docs/superpowers/specs/2026-11-16-backstage-design.md): the LAN Gateway only, a
// Kubernetes reader without Secrets, logs or exec, one PostgreSQL instance never backed up, the catalog read from
// the repository Argo CD syncs, and always in the sandbox
func TestBackstageRender(t *testing.T) {
	const chart = "platform/backstage"
	for _, env := range []string{"", "dev"} {
		route := `select(.kind == "HTTPRoute" and .metadata.name == "backstage") | .spec`
		assert.Equal(t, "istio-system/gateway", renderVelero(t, chart, env, route+` | [.parentRefs[] | .namespace + "/" + .name] | join(",")`), "env %q", env)

		rules := renderVelero(t, chart, env, `select(.kind == "ClusterRole" and .metadata.name == "backstage-read") | .rules | @json`)
		assert.NotEmpty(t, rules, "env %q: no ClusterRole backstage-read", env)
		for _, forbidden := range []string{`"secrets"`, `"pods/log"`, `"pods/exec"`, `"*"`} {
			assert.NotContains(t, rules, forbidden, "env %q", env)
		}
		for _, verb := range []string{`"create"`, `"update"`, `"patch"`, `"delete"`} {
			assert.NotContains(t, rules, verb, "env %q", env)
		}

		// One pod at a time: two starting together raced on the schemas and left a migration lock behind (the
		// sandbox, 2026-11-17)
		assert.Equal(t, "Recreate", renderVelero(t, chart, env, `select(.kind == "Deployment" and .metadata.name == "backstage") | .spec.strategy.type`), "env %q", env)

		// The CloudNativePG operator (outside the mesh, no identity) polls the instance's status port: the allow beside
		// the PeerAuthentication, as forgejo-db's
		status := `select(.kind == "AuthorizationPolicy" and .metadata.name == "allow-cnpg-status") | .spec`
		assert.Equal(t, "backstage-db", renderVelero(t, chart, env, status+` | .selector.matchLabels."cnpg.io/cluster"`), "env %q", env)
		assert.Equal(t, "8000", renderVelero(t, chart, env, status+` | .rules[0].to[0].operation.ports[0]`), "env %q", env)

		db := `select(.kind == "Cluster" and .metadata.name == "backstage-db") | .spec`
		assert.Equal(t, "1", renderVelero(t, chart, env, db+` | .instances`), "env %q", env)
		// One instance's PodDisruptionBudget allows no eviction: it blocked the node drains of v0.11.0's deploy
		assert.Equal(t, "false", renderVelero(t, chart, env, db+` | .enablePDB`), "env %q", env)
		assert.Equal(t, "none", renderVelero(t, chart, env, db+` | .inheritedMetadata.labels."homelab/backup"`), "env %q", env)

		// A pod killed while migrating left the lock taken and every later start failed (release #151's sandbox): an
		// init container releases it, with the database's own psql
		init := `select(.kind == "Deployment" and .metadata.name == "backstage") | .spec.template.spec.initContainers[] | select(.name == "release-migration-locks")`
		assert.Equal(t, renderVelero(t, chart, env, db+` | .imageName`), renderVelero(t, chart, env, init+` | .image`), "env %q", env)
		assert.Equal(t, "backstage-db-app", renderVelero(t, chart, env, init+` | .env[] | select(.name == "DATABASE_URI") | .valueFrom.secretKeyRef.name`), "env %q", env)
		// It also drops a schema whose first migration was cut before knex recorded it (#311's sandbox: "relation
		// locations already exists" at every start), and never one with a recorded migration
		assert.Contains(t, renderVelero(t, chart, env, init+` | .args[0]`), "IF NOT recorded AND s <> 'public' THEN EXECUTE format('DROP SCHEMA %I CASCADE', s)", "env %q", env)

		// No liveness check until the migrations are done: readiness answers 503 until every plugin has started
		probe := `select(.kind == "Deployment" and .metadata.name == "backstage") | .spec.template.spec.containers[0].startupProbe`
		assert.Equal(t, "60 /.backstage/health/v1/readiness 7007", renderVelero(t, chart, env, probe+` | (.failureThreshold | tostring) + " " + .httpGet.path + " " + (.httpGet.port | tostring)`), "env %q", env)
	}

	env := func(e, name string) string {
		return renderVelero(t, chart, e, `select(.kind == "Deployment" and .metadata.name == "backstage") | .spec.template.spec.containers[0].env[] | select(.name == "`+name+`") | .value`)
	}
	// What Argo CD syncs: production's ops/homelab on Forgejo, the sandbox's GitHub branch
	assert.Equal(t, "http://forgejo-http.forgejo:3000/ops/homelab/src/branch/master/catalog-info.yaml", env("", "CATALOG_LOCATION"))
	assert.Equal(t, "https://github.com/duongle-steven/homelab/blob/sandbox/catalog-info.yaml", env("dev", "CATALOG_LOCATION"))
	assert.Equal(t, "https://github.com/duongle-steven/homelab/blob/sandbox/backstage/templates/templates.yaml", env("dev", "TEMPLATES_LOCATION"))
	assert.Equal(t, "https://backstage.127-0-0-1.nip.io", env("dev", "BACKSTAGE_BASE_URL"))

	// Production runs the image master's workflow built and signed (verify-backstage-image), pinned by digest
	image := renderVelero(t, chart, "", `select(.kind == "Deployment" and .metadata.name == "backstage") | .spec.template.spec.containers[0].image`)
	assert.Regexp(t, `^ghcr\.io/duongle-steven/homelab-backstage@sha256:[0-9a-f]{64}$`, image)
	assert.NotContains(t, image, "sha256:0000000000000000000000000000000000000000000000000000000000000000")
	assert.NotContains(t, renderVelero(t, "system/argocd", "", `select(.kind == "ApplicationSet" and .metadata.name == "root") | @json`),
		`"path":"platform/backstage","exclude":true`)

	// The sandbox syncs it with its group backstage (test/scopes.yaml)
	assert.Contains(t, renderVelero(t, "system/argocd", "dev", `select(.kind == "ApplicationSet" and .metadata.name == "root") | .spec.generators[] | select(.matrix.generators[0].clusters.selector.matchLabels["homelab/group-backstage"] == "true") | @json`),
		`"path":"platform/backstage"`)
}

// CloudNativePG 1.31 revokes CONNECT from PUBLIC on a new cluster's postgres database, where Backstage checked that its
// own database exists (every plugin failed "permission denied for database"): CloudNativePG creates it, so Backstage
// only makes its plugins' schemas in it
func TestBackstageDatabaseExists(t *testing.T) {
	out, err := exec.Command("yq", `.backend.database | [.ensureExists, .ensureSchemaExists, .pluginDivisionMode] | map(tostring) | join(" ")`,
		filepath.Join(repo.Root(), "backstage/app-config.yaml")).CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Equal(t, "false true schema", strings.TrimSpace(string(out)))
}
