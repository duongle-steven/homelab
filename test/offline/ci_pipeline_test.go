package offline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The golden path's template (step 10f): one volume per run for its steps, gone when the run ends; the run kept 7 days, its pods gone on success; the
// build is the labelled pod in its own user namespace; publishing (push, SBOM, signature, the commit's tag) only when the settings step
// says so (a push to the default branch, TestCISettings); every result reported to Forgejo; every image pinned
func TestCIPipelineRender(t *testing.T) {
	for env, domain := range map[string]string{"": "hoangduong.dev", "dev": "127-0-0-1.nip.io"} {
		render := func(expr string) string {
			return renderVelero(t, "platform/ci", env, `select(.kind == "WorkflowTemplate" and .metadata.name == "pipeline") | `+expr)
		}
		assert.Equal(t, "main report ci-pipeline", render(`.spec.entrypoint + " " + .spec.onExit + " " + .spec.serviceAccountName`), env)
		assert.Equal(t, "604800 OnPodSuccess", render(`(.spec.ttlStrategy.secondsAfterCompletion | tostring) + " " + .spec.podGC.strategy`), env)
		assert.Equal(t, "OnWorkflowCompletion", render(`.spec.volumeClaimGC.strategy`), env, "a failed run's volume goes too: Argo's default keeps it until the run's TTL")
		assert.Equal(t, "work ReadWriteOnce none", render(`.spec.volumeClaimTemplates[] | .metadata.name + " " + .spec.accessModes[0] + " " + .metadata.labels."homelab/backup"`), env)
		assert.Equal(t, "repo sha ref event default-branch", render(`[.spec.arguments.parameters[].name] | join(" ")`), env)

		steps := render(`.spec.templates[] | select(.name == "main") | .steps[][] | .name + " " + .template + " " + (.when // "always")`)
		assert.Equal(t, strings.Join([]string{
			"pending status always",
			"clone clone always",
			"settings settings always",
			"cache-fetch cache {{steps.settings.outputs.parameters.cache}} == true",
			"build build {{steps.settings.outputs.parameters.build}} == true",
			"push push {{steps.settings.outputs.parameters.publish}} == true && {{steps.settings.outputs.parameters.build}} == true",
			"sbom sbom {{steps.settings.outputs.parameters.publish}} == true && {{steps.settings.outputs.parameters.build}} == true",
			"sign sign {{steps.settings.outputs.parameters.publish}} == true && {{steps.settings.outputs.parameters.build}} == true",
			"publish publish {{steps.settings.outputs.parameters.publish}} == true && {{steps.settings.outputs.parameters.build}} == true",
			"cache-save cache {{steps.settings.outputs.parameters.publish}} == true && {{steps.settings.outputs.parameters.cache}} == true",
		}, "\n"), steps, env)

		// The cache only saves time: a run never fails for it, and only a run that publishes writes it
		assert.Equal(t, "cache-fetch fetch true true\ncache-save save true true", render(`.spec.templates[] | select(.name == "main") | .steps[][] | select(.continueOn != null) |
			.name + " " + .arguments.parameters[0].value + " " + (.continueOn.failed | tostring) + " " + (.continueOn.error | tostring)`), env)

		assert.Equal(t, "600", render(`.spec.templates[] | select(.name == "cache") | .activeDeadlineSeconds`), env, "a cache step that hangs would hold the run")

		build := `.spec.templates[] | select(.name == "build")`
		assert.Equal(t, "build", render(build+` | .metadata.labels."homelab/ci-step"`), env)
		assert.Equal(t, `{"hostUsers": false}`, render(build+` | .podSpecPatch`), env)
		assert.Equal(t, "null", render(build+` | .securityContext.seccompProfile`), env, "the mutation gives it homelab/buildah.json")
		assert.Equal(t, "false", render(build+` | .script.securityContext.allowPrivilegeEscalation`), env, "Kyverno's restricted set: Buildah needs no setuid in its user namespace")
		assert.Equal(t, "", render(`.spec.templates[] | select(.name != "build" and .name != "main" and .name != "report") | select(.securityContext.seccompProfile.type != "RuntimeDefault") | .name`), env)
		assert.Contains(t, render(build+` | .script.source`), `ref="registry.$DOMAIN/$IMAGE:$SHA"`, env)
		// Pushed under a tag no Warehouse takes: the commit's tag comes from publish, after sign (TestCIPublishTagsTheSignedDigest)
		push := `.spec.templates[] | select(.name == "push")`
		assert.Contains(t, render(push+` | .script.source`), `oci:/work/image:built "docker://registry.$DOMAIN/$IMAGE:pending-signature"`, env)
		// A repository's own commands run in the build: it holds no Secret, by environment or by volume
		assert.NotRegexp(t, `secret|envFrom`, render(build+` | .script.env, .script.envFrom // "", .initContainers // ""`), env)
		assert.Regexp(t, `^work no-token( dev-ca)? build-tmp$`, render(build+` | [.script.volumeMounts[].name] | join(" ")`), env)
		// Buildah's cache mounts, off the container's own layer: Falco would take the programs a build runs there for dropped ones
		assert.Equal(t, "/var/tmp", render(build+` | .script.volumeMounts[] | select(.name == "build-tmp") | .mountPath`), env)
		assert.Equal(t, "6Gi", render(`.spec.volumeClaimTemplates[0].spec.resources.requests.storage`), env, "the source, the built image and the compressed cache")
		assert.Empty(t, render(`.spec.templates[] | select(.sidecars != null) | .name`), env)
		// No step's container gets the Kubernetes API token: the API server's admission leaves a container that mounts its path alone
		assert.Equal(t, "status clone settings build push cache sbom sign publish", render(`[.spec.templates[] | select((.script // .container).volumeMounts[] | (.name == "no-token" and .mountPath == "/var/run/secrets/kubernetes.io/serviceaccount")) | .name] | join(" ")`), env)
		assert.Equal(t, "{}", render(`.spec.volumes[] | select(.name == "no-token") | .emptyDir`), env)
		assert.Equal(t, "push cache sbom sign publish", render(`[.spec.templates[] | select([(.script // .container).env[] | select(.valueFrom.secretKeyRef.name == "registry")] | length > 0) | .name] | join(" ")`), env)
		assert.Contains(t, render(`.spec.templates[] | select(.name == "publish") | .script.source`), `"$registry/$SHA"`, env)
		assert.Equal(t, strings.Repeat(domain+"\n", 8)+domain, render(`.spec.templates[] | (.script // .container) | .env[] | select(.name == "DOMAIN") | .value`), env, "every step but the steps-only templates")
		assert.Equal(t, "ci-signer", render(`.spec.templates[] | select(.name == "sign") | .serviceAccountName`), env)
		assert.Contains(t, render(`.spec.templates[] | select(.name == "sign") | .script.source`), "--key hashivault://ci-signing", env)
		assert.Contains(t, render(`.spec.templates[] | select(.name == "status") | .script.source`), `https://git.$DOMAIN/api/v1/repos/$REPO/statuses/$SHA`, env)
		assert.Equal(t, "{{workflow.status}}", render(`.spec.templates[] | select(.name == "report") | .steps[][] | .arguments.parameters[] | select(.name == "state") | .value`), env)

		// Every step names its command: Argo's executor would otherwise ask the registry from the controller, whose
		// egress forbids it
		assert.Empty(t, render(`.spec.templates[] | select(.container != null or .script != null) | select(((.container // .script).command // []) | length == 0) | .name`), env)
		// Pinned: a tag with a version, never latest
		for _, image := range strings.Split(render(`.. | select(has("image")) | .image`), "\n") {
			assert.Regexp(t, `:v?[0-9]+\.[0-9]+(\.[0-9]+)?(-dev)?$`, image, env)
		}
	}
}
