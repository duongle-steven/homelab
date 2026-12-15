package offline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The scheduled rotation (platform/secrets-rotation): daily at 03:00, one run at a time, on lab's image pinned by digest
// in production; it may exec only into ntfy and list pods without restarting any only in ci (step 11b, step 10f)
func TestSecretsCronJobRender(t *testing.T) {
	const cron = `select(.kind == "CronJob")`
	assert.Equal(t, `0 3 * * *`, renderVelero(t, "platform/secrets-rotation", "", cron+` | .spec.schedule`))
	assert.Equal(t, "Forbid", renderVelero(t, "platform/secrets-rotation", "", cron+` | .spec.concurrencyPolicy`))
	assert.Equal(t, "null", renderVelero(t, "platform/secrets-rotation", "", cron+` | .spec.suspend`), "production runs lab's released image")
	assert.Equal(t, "null", renderVelero(t, "platform/secrets-rotation", "dev", cron+` | .spec.suspend`))
	pod := cron + ` | .spec.jobTemplate.spec.template.spec`
	assert.Regexp(t, `^ghcr\.io/duongle-steven/homelab-lab@sha256:[0-9a-f]{64}$`, renderVelero(t, "platform/secrets-rotation", "", pod+` | .containers[0].image`))
	// Only the sandbox's image, built from the checkout, has no digest to pin
	exception := `select(.kind == "PolicyException") | .metadata.name`
	assert.Empty(t, renderVelero(t, "platform/secrets-rotation", "", exception))
	assert.Equal(t, "secrets-rotation", renderVelero(t, "platform/secrets-rotation", "dev", exception))
	assert.Equal(t, "homelab-lab:dev", renderVelero(t, "platform/secrets-rotation", "dev", pod+` | .containers[0].image`))
	assert.Equal(t, "secrets rotate --scheduled --in-cluster", renderVelero(t, "platform/secrets-rotation", "dev", pod+` | .containers[0].args | join(" ")`))
	assert.Equal(t, "openbao", renderVelero(t, "platform/secrets-rotation", "dev", pod+` | .volumes[] | select(.name == "openbao-token") | .projected.sources[0].serviceAccountToken.audience`))

	roles := renderVelero(t, "platform/secrets-rotation", "", `select(.kind == "Role") | .metadata.namespace`)
	// Its access to the readers' namespaces is theirs (system/secret-store's rotationReaders); not argocd: Forgejo's
	// tokens rotate from the workstation. None in openbao: it reaches OpenBao through the mesh, never the API server's
	// service proxy (which a meshed pod on another node refuses)
	assert.ElementsMatch(t, []string{"secrets-rotation", "velero"}, strings.Fields(roles))
	role := `select(.kind == "Role" and .metadata.name == "secrets-rotation") | `
	assert.Contains(t, renderSecretStoreFor(t, "ntfy", role+`.rules[].resources[]`), "pods/exec")
	for _, ns := range []string{"ci", "zot", "monitoring-system"} {
		assert.NotContains(t, renderSecretStoreFor(t, ns, role+`.rules[].resources[]`), "pods/exec", ns)
		assert.NotContains(t, renderSecretStoreFor(t, ns, role+`.rules[].resources[]`), "persistentvolumeclaims", ns)
	}
	assert.Empty(t, renderSecretStoreFor(t, "argocd", role+`.metadata.name`), "Forgejo's tokens rotate from the workstation")
	// The golden path's idle wait lists its runs; nothing there is restarted or deleted
	assert.Equal(t, "argoproj.io workflows get,list", renderSecretStoreFor(t, "ci", role+`.rules[] | select(.resources[0] != "externalsecrets") | .apiGroups[0] + " " + (.resources | join(",")) + " " + (.verbs | join(","))`))
	// Only named objects are changed: Alertmanager's namespace allows refreshing one ExternalSecret and nothing else
	assert.Equal(t, "externalsecrets ntfy", renderSecretStoreFor(t, "monitoring-system", role+`.rules[] | .resources[0] + " " + (.resourceNames | join(","))`))
	// A new cluster is not overdue: the CronJob counts from its creation until its first success
	assert.Contains(t, renderVelero(t, "platform/secrets-rotation", "", `select(.kind == "PrometheusRule") | .spec.groups[0].rules[] | select(.alert == "SecretRotationOverdue") | .expr`), "kube_cronjob_created")
	assert.Equal(t, "production", renderVelero(t, "platform/secrets-rotation", "", pod+` | .containers[0].env[] | select(.name == "HOMELAB_ENV") | .value`))
	assert.Equal(t, "sandbox", renderVelero(t, "platform/secrets-rotation", "dev", pod+` | .containers[0].env[] | select(.name == "HOMELAB_ENV") | .value`))
	alerts := renderVelero(t, "platform/secrets-rotation", "", `select(.kind == "PrometheusRule") | .spec.groups[0].rules[].alert`)
	assert.Equal(t, []string{"SecretRotationFailed", "SecretRotationOverdue"}, strings.Fields(alerts))
}
