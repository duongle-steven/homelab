package offline

import (
	"slices"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 12b-3a step 1 (docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md): Kyverno refuses at admission, fails
// closed outside the four system namespaces, judges pods only at admission, and runs three admission replicas in
// production

// kyvernoExcluded are the namespaces Kyverno's webhooks never see: what Kyverno itself, DNS, Ceph and the mesh need to
// start while Kyverno is down *(user, 2026-11-29)*
var kyvernoExcluded = []string{"istio-system", "kube-system", "kyverno", "rook-ceph"}

// The signature policies audit until the first release signs (CLAUDE.md, before the first production deploy)
var kyvernoAuditOnly = []string{"verify-backstage-image", "verify-ci-images", "verify-lab-image"}

func TestKyvernoEnforce(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		t.Run("env="+env, func(t *testing.T) {
			q := func(expr string) string { return render.Yq(t, "system/kyverno", env, expr) }

			names := strings.Split(q(`select(.kind == "ValidatingPolicy") | .metadata.name`), "\n")
			require.GreaterOrEqual(t, len(names), 20, "the chart's Pod Security policies and ours")
			for _, name := range names {
				policy := `select(.kind == "ValidatingPolicy" and .metadata.name == "` + name + `")`
				assert.Equal(t, "Deny", q(policy+` | .spec.validationActions | join(",")`), name)
				assert.Equal(t, "Fail", q(policy+` | .spec.failurePolicy`), name)
				// The four namespaces are left out by the policy too, whatever Kyverno's webhook selector does
				conditions := q(policy + ` | .spec.matchConditions[].expression`)
				for _, ns := range kyvernoExcluded {
					assert.Regexp(t, `request\.namespace in \[[^]]*['"]`+ns+`['"]`, conditions, "%s leaves out %s", name, ns)
				}
			}

			images := strings.Split(q(`select(.kind == "ImageValidatingPolicy") | .metadata.name`), "\n")
			slices.Sort(images)
			if env == "" {
				assert.Equal(t, kyvernoAuditOnly, images)
			}
			for _, name := range images {
				policy := `select(.kind == "ImageValidatingPolicy" and .metadata.name == "` + name + `")`
				assert.Equal(t, "Audit", q(policy+` | .spec.validationActions | join(",")`), name)
				assert.Equal(t, "Ignore", q(policy+` | .spec.failurePolicy`), name)
				timeout := q(policy + ` | .spec.webhookConfiguration.timeoutSeconds`)
				assert.Contains(t, []string{"5", "10"}, timeout, "%s: a slow signature service never holds a pod long", name)
			}

			// Kyverno's webhooks: the four namespaces out, the pods' controllers not sent (pods only at admission)
			config := `select(.kind == "ConfigMap" and .metadata.name == "kyverno")`
			selector := q(config + ` | .data.webhooks | from_json | [.namespaceSelector.matchExpressions[] | select(.key == "kubernetes.io/metadata.name" and .operator == "NotIn") | .values[]] | sort | join(",")`)
			assert.Equal(t, strings.Join(kyvernoExcluded, ","), selector)
			controllers := q(config + ` | .data.matchConditions`)
			for _, kind := range []string{"deployments", "statefulsets", "daemonsets", "replicasets", "jobs", "cronjobs"} {
				assert.Contains(t, controllers, kind, "Kyverno's webhooks skip %s: a refused controller would stop Argo CD's sync or a CronJob's run while Kyverno is down", kind)
			}

			admission := `select(.kind == "Deployment" and .metadata.name == "kyverno-admission-controller")`
			assert.NotContains(t, q(admission+` | .spec.template.spec.containers[0].args | join(" ")`), "forceFailurePolicyIgnore=true")
			if env == "" {
				assert.Equal(t, "3", q(admission+` | .spec.replicas`))
				assert.Equal(t, "kubernetes.io/hostname", q(admission+` | .spec.template.spec.affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution[0].topologyKey`))
				assert.Equal(t, "1", q(`select(.kind == "PodDisruptionBudget" and .metadata.name == "kyverno-admission-controller") | .spec.maxUnavailable`))
			} else {
				assert.Equal(t, "1", q(admission+` | .spec.replicas`))
			}
		})
	}
}
