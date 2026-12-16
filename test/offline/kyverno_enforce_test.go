package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 12b-3a step 1 (docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md): Kyverno refuses at admission, fails
// closed outside the four system namespaces, judges pods only at admission, and runs three admission replicas in
// production

// kyvernoExcluded are the namespaces Kyverno's webhooks never see: what Kyverno itself, DNS, Ceph and the mesh need to
// start while Kyverno is down *(user, 2026-11-29)*
var kyvernoExcluded = []string{"istio-system", "kube-system", "kyverno", "rook-ceph"}

// The image signature policies: those of the images GitHub Actions signs on master refuse at admission since the
// first release signed (v0.8.0); verify-ci-images audits until Kyverno reads zot (12b-3c, zot's OIDC tokens)
var kyvernoImagePolicies = []string{"verify-backstage-image", "verify-ci-images", "verify-lab-image", "verify-tessdata-image"}
var kyvernoAuditOnly = []string{"verify-ci-images"}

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
				// Pods only at admission: Kyverno builds each policy's webhook from its matchConditions (the chart's
				// config.matchConditions reach only Kyverno's own webhooks, seen on the sandbox), so the policy itself
				// sends no controller (Deployment, Job...) to admission
				assert.Contains(t, conditions, "request.resource.resource == 'pods'", "%s judges only pods at admission", name)
				// A pod's metadata-only update (a finalizer removed by the Job controller or the garbage collector,
				// CloudNativePG relabelling its primary) is never refused while Kyverno is down; a changed spec (an
				// image swapped on a bare pod) still is
				assert.Contains(t, conditions, "request.operation != 'UPDATE' || object.spec != oldObject.spec", "%s skips metadata-only updates", name)
				for _, ns := range kyvernoExcluded {
					assert.Regexp(t, `request\.namespace in \[[^]]*['"]`+ns+`['"]`, conditions, "%s leaves out %s", name, ns)
				}
			}

			images := strings.Split(q(`select(.kind == "ImageValidatingPolicy") | .metadata.name`), "\n")
			slices.Sort(images)
			if env == "" {
				assert.Equal(t, kyvernoImagePolicies, images)
			}
			for _, name := range images {
				policy := `select(.kind == "ImageValidatingPolicy" and .metadata.name == "` + name + `")`
				conditions := q(policy + ` | .spec.matchConditions[].expression`)
				// Pods only, as the ValidatingPolicies: autogen sent Deployments and CronJobs too, and production's
				// verification (6 to 12 s) timed two of them out in two days (2026-12-16)
				assert.Contains(t, conditions, "request.resource.resource == 'pods'", "%s judges only pods at admission", name)
				assert.Contains(t, conditions, "request.operation != 'UPDATE' || object.spec != oldObject.spec", "%s skips metadata-only updates", name)
				for _, ns := range kyvernoExcluded {
					assert.Regexp(t, `request\.namespace in \[[^]]*['"]`+ns+`['"]`, conditions, "%s leaves out %s", name, ns)
				}
				if slices.Contains(kyvernoAuditOnly, name) {
					assert.Equal(t, "Audit", q(policy+` | .spec.validationActions | join(",")`), name)
					assert.Equal(t, "Ignore", q(policy+` | .spec.failurePolicy`), name)
					assert.Equal(t, "10", q(policy+` | .spec.webhookConfiguration.timeoutSeconds`), "%s: a slow zot never holds a pod long", name)
					continue
				}
				assert.Equal(t, "Deny", q(policy+` | .spec.validationActions | join(",")`), name)
				assert.Equal(t, "Fail", q(policy+` | .spec.failurePolicy`), name)
				// Kubernetes' maximum: a refused pod is retried by its controller, a timed-out one too, but 10 s was
				// below what production measured
				assert.Equal(t, "30", q(policy+` | .spec.webhookConfiguration.timeoutSeconds`), name)
			}

			// Kyverno's webhooks: the four namespaces out, the pods' controllers not sent (pods only at admission)
			config := `select(.kind == "ConfigMap" and .metadata.name == "kyverno")`
			selector := q(config + ` | .data.webhooks | from_json | [.namespaceSelector.matchExpressions[] | select(.key == "kubernetes.io/metadata.name" and .operator == "NotIn") | .values[]] | sort | join(",")`)
			assert.Equal(t, strings.Join(kyvernoExcluded, ","), selector)
			assert.Equal(t, "null", q(config+` | .data.matchConditions // "null"`), "config.matchConditions reach only Kyverno's own webhooks: the policies carry pods-only")

			admission := `select(.kind == "Deployment" and .metadata.name == "kyverno-admission-controller")`
			assert.NotContains(t, q(admission+` | .spec.template.spec.containers[0].args | join(" ")`), "forceFailurePolicyIgnore=true")
			if env == "" {
				assert.Equal(t, "3", q(admission+` | .spec.replicas`))
				assert.Equal(t, "kubernetes.io/hostname", q(admission+` | .spec.template.spec.affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution[0].topologyKey`))
				// Two of three answering: minAvailable, since Helm 4 (Argo CD's) cannot null the chart's default for it
				pdb := `select(.kind == "PodDisruptionBudget" and .metadata.name == "kyverno-admission-controller")`
				assert.Equal(t, "2", q(pdb+` | .spec.minAvailable`))
				assert.Equal(t, "null", q(pdb+` | .spec.maxUnavailable`))
			} else {
				assert.Equal(t, "1", q(admission+` | .spec.replicas`))
			}
		})
	}
}

// Only Argo CD's application controller (from git) and an admin kubeconfig (system:masters, until G6 brings OIDC)
// create or change a PolicyException; the expression's behaviour is proven on the sandbox (test/e2e, PolicyEnforce)
// Every Kyverno controller names its replicas, so Argo CD owns the field and puts it back: the chart's pre-delete hook
// (scale-to-zero, run by Argo CD when the Application is deleted) or a person scaling a controller down otherwise
// leaves it at zero, and a reports controller at zero stops the background scans and the reports with no alert (the
// sandbox, 2026-12-01, when Kyverno moved into its core)
func TestKyvernoControllersReplicas(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		t.Run("env="+env, func(t *testing.T) {
			deployments := render.Yq(t, "system/kyverno", env, `select(.kind == "Deployment") | .metadata.name + " " + (.spec.replicas // "unset")`)
			require.Contains(t, deployments, "kyverno-reports-controller")
			for _, line := range strings.Split(deployments, "\n") {
				assert.NotContains(t, line, "unset", "%s names its replicas", strings.Fields(line)[0])
			}
		})
	}
}

func TestPolicyExceptionAdmission(t *testing.T) {
	controller := render.Yq(t, "system/argocd", "", `select(.kind == "ServiceAccount" and (.metadata.name | test("application-controller$"))) | .metadata.name`)
	require.Equal(t, "argocd-application-controller", controller, "the controller's service account, matched by name below")
	for _, env := range []string{"", "dev"} {
		q := func(expr string) string { return render.Yq(t, "system/kyverno", env, expr) }
		vap := `select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "policy-exception-admission")`
		assert.Equal(t, "Fail", q(vap+` | .spec.failurePolicy`))
		assert.Equal(t, "kyverno.io,policies.kyverno.io", q(vap+` | .spec.matchConstraints.resourceRules[0].apiGroups | sort | join(",")`), "both PolicyException kinds")
		assert.Equal(t, "policyexceptions", q(vap+` | .spec.matchConstraints.resourceRules[0].resources[0]`))
		assert.Equal(t, "CREATE,UPDATE", q(vap+` | .spec.matchConstraints.resourceRules[0].operations | sort | join(",")`))
		expression := q(vap + ` | .spec.validations[0].expression`)
		assert.Contains(t, expression, "'system:serviceaccount:argocd:"+controller+"'")
		assert.Contains(t, expression, "'system:masters' in request.userInfo.groups")
		// The garbage collector removes a pruned exception's foregroundDeletion finalizer with an update: one that
		// leaves the spec alone is let through, or Argo CD's prune never finishes
		assert.Contains(t, expression, "(request.operation == 'UPDATE' && object.spec == oldObject.spec)")
		assert.NotContains(t, expression, "argocd-server", "live edits in Argo CD's UI never create an exception")
		assert.Contains(t, q(vap+` | .spec.validations[0].message`), "docs/how-to/operate/policy.md")
		binding := `select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "policy-exception-admission")`
		assert.Equal(t, "policy-exception-admission", q(binding+` | .spec.policyName`))
		assert.Equal(t, "Deny", q(binding+` | .spec.validationActions | join(",")`))

		// No namespace admin gets PolicyException writes through Kyverno's aggregated ClusterRoles
		aggregated := q(`select(.kind == "ClusterRole" and .metadata.labels["rbac.authorization.k8s.io/aggregate-to-admin"] == "true") | .rules[] | select((.resources // []) | contains(["policyexceptions"])) | .verbs | join(",")`)
		assert.Empty(t, aggregated, "env=%q", env)
	}
	blacklist := render.Yq(t, "system/argocd-config", "", `select(.kind == "AppProject" and .metadata.name == "delivered") | .spec.namespaceResourceBlacklist[] | .group + "/" + .kind`)
	assert.Contains(t, strings.Split(blacklist, "\n"), "policies.kyverno.io/PolicyException", "a release file cannot carry an exception")
	assert.Contains(t, strings.Split(blacklist, "\n"), "kyverno.io/PolicyException")
}

// Fail-closed admission needs a person to hear when it stops answering (promtool on
// fixtures/kyverno-admission-rule-tests.yaml)
func TestKyvernoAdmissionRules(t *testing.T) {
	rule := `select(.kind == "PrometheusRule" and .metadata.name == "kyverno-admission")`
	spec := render.Yq(t, "system/kyverno", "", rule+` | .spec`)
	require.NotEmpty(t, spec)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(spec), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/kyverno-admission-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}
