package e2e

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Kyverno refuses at admission (12b-3a, docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md): the specs' own
// pods meet Pod Security restricted like every workload, as an unprivileged user with nothing to escalate

// restrictedPodSecurity is the pod-level securityContext Pod Security restricted asks for
var restrictedPodSecurity = map[string]any{
	"runAsNonRoot":   true,
	"runAsUser":      65534,
	"runAsGroup":     65534,
	"seccompProfile": map[string]any{"type": "RuntimeDefault"},
}

// restrictedContainerSecurity is the container-level securityContext Pod Security restricted asks for
var restrictedContainerSecurity = map[string]any{
	"allowPrivilegeEscalation": false,
	"capabilities":             map[string]any{"drop": []string{"ALL"}},
}

// restrictedRun returns the arguments that make `kubectl run <name>` create a restricted pod (a strategic merge
// override: its container keeps the image and command kubectl run gives it)
func restrictedRun(name string) []string {
	overrides, err := json.Marshal(map[string]any{
		"spec": map[string]any{
			"securityContext": restrictedPodSecurity,
			"containers":      []map[string]any{{"name": name, "securityContext": restrictedContainerSecurity}},
		},
	})
	if err != nil {
		panic(err)
	}
	return []string{"--override-type=strategic", "--overrides=" + string(overrides)}
}

// restrictedDeployment is a one-replica Deployment manifest (JSON) whose pod is restricted, labelled app=<name>
func restrictedDeployment(name, image string, command ...string) string {
	container := map[string]any{"name": name, "image": image, "securityContext": restrictedContainerSecurity}
	if len(command) > 0 {
		container["command"] = command
	}
	manifest, err := json.Marshal(map[string]any{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata":   map[string]any{"name": name, "labels": map[string]string{"app": name}},
		"spec": map[string]any{
			"replicas": 1,
			"selector": map[string]any{"matchLabels": map[string]string{"app": name}},
			"template": map[string]any{
				"metadata": map[string]any{"labels": map[string]string{"app": name}},
				"spec": map[string]any{
					"securityContext": restrictedPodSecurity,
					"containers":      []map[string]any{container},
				},
			},
		},
	})
	if err != nil {
		panic(fmt.Sprint("restrictedDeployment: ", err))
	}
	return string(manifest)
}

// adminException excuses the pods named in namespace from Kyverno's policies, created with the admin kubeconfig (the
// only way besides Argo CD: system/kyverno/templates/exception-admission.yaml), for a spec whose probe must break them
// (it runs as root). Kyverno takes a new exception within seconds; the caller retries its pod until it is admitted
func adminException(ctx context.Context, namespace, name string, pods []string, policies ...string) {
	GinkgoHelper()
	var refs []map[string]string
	for _, p := range policies {
		refs = append(refs, map[string]string{"name": p, "kind": "ValidatingPolicy"})
	}
	match := "true"
	if len(pods) > 0 {
		quoted, err := json.Marshal(pods)
		Expect(err).NotTo(HaveOccurred())
		match = "object.metadata.name in " + string(quoted)
	}
	manifest, err := json.Marshal(map[string]any{
		"apiVersion": "policies.kyverno.io/v1",
		"kind":       "PolicyException",
		"metadata":   map[string]any{"name": name},
		"spec": map[string]any{
			"policyRefs":      refs,
			"matchConditions": []map[string]string{{"name": "pods", "expression": match}},
		},
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(kube.Apply(ctx, namespace, string(manifest))).To(Succeed())
}

// rootPolicies are the restricted policies a pod running as root breaks, whatever else it states
var rootPolicies = []string{"require-run-as-nonroot", "require-run-as-non-root-user"}
