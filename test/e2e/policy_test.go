package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// privilegedNamespaces are labelled pod-security.kubernetes.io/enforce=privileged (system/argocd/values.yaml's
// templatePatch); every other managed namespace is baseline
var privilegedNamespaces = []string{"istio-system", "rook-ceph", "loki", "monitoring-system", "csi-hostpath", "falco", "tailscale", "wireguard"}

// In the sandbox: Kyverno refuses at admission and fails closed outside four system namespaces (12b-3a,
// docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md), its reports show no repository workload failing,
// only Argo CD and an admin kubeconfig create a PolicyException, and Pod Security Admission refuses privileged pods
// outside the namespaces that need them
var _ = Describe("Policy", Serial, Label("sandbox", "testbed", "policy"), func() {
	BeforeEach(func(ctx SpecContext) {
		waitForDeployment(ctx, "kyverno", "kyverno-admission-controller")
	}, NodeTimeout(15*time.Minute))

	// The webhooks that judge pods fail closed and never see the four namespaces Kyverno must not wait for; only the
	// audited signature policies' webhook ignores an unreachable Kyverno
	It("fails closed", func(ctx SpecContext) {
		var configs struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
				Webhooks []struct {
					Name              string          `json:"name"`
					FailurePolicy     string          `json:"failurePolicy"`
					ObjectSelector    json.RawMessage `json:"objectSelector"`
					NamespaceSelector json.RawMessage `json:"namespaceSelector"`
					MatchConditions   json.RawMessage `json:"matchConditions"`
				} `json:"webhooks"`
			} `json:"items"`
		}
		kubectlJSON(ctx, &configs, "get", "validatingwebhookconfigurations", "-l", "webhook.kyverno.io/managed-by=kyverno")
		closed := 0
		for _, c := range configs.Items {
			if !strings.Contains(c.Metadata.Name, "resource") {
				continue
			}
			for _, w := range c.Webhooks {
				// The ValidatingPolicies' webhooks (Kyverno's own, protect-generation-labels, judges its generated
				// resources by label and is not a pod's)
				if w.FailurePolicy != "Fail" || !strings.HasPrefix(w.Name, "vpol.") {
					continue
				}
				closed++
				for _, ns := range []string{"kube-system", "kyverno", "rook-ceph", "istio-system"} {
					Expect(string(w.NamespaceSelector)).To(ContainSubstring(`"`+ns+`"`), "%s/%s sees %s", c.Metadata.Name, w.Name, ns)
				}
				Expect(string(w.MatchConditions)).To(ContainSubstring(`request.resource.resource == 'pods'`), "%s/%s judges the pods' controllers at admission", c.Metadata.Name, w.Name)
			}
		}
		Expect(closed).NotTo(BeZero(), "no fail-closed Kyverno webhook for pods")
	}, SpecTimeout(5*time.Minute))

	// A pod breaking restricted is refused; a Deployment breaking it is accepted and its ReplicaSet reports the
	// refusal (pods only at admission); while no admission replica answers a new pod is refused outside the four
	// namespaces and admitted in kube-system, and once Kyverno is back the Deployment's pod starts by itself
	It("refuses at admission", func(ctx SpecContext) {
		namespace := fmt.Sprint("policy-test-", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, namespace)).To(Succeed()) }, NodeTimeout(5*time.Minute))

		out, err := kube.Kubectl(ctx, namespace, "run", "bare", "--image=docker.io/library/busybox:1.37.0", "--restart=Never", "--", "sleep", "300")
		Expect(err).To(HaveOccurred(), "a pod breaking restricted was admitted:\n%s", out)
		Expect(out).To(ContainSubstring("denied the request"))
		Expect(out).To(ContainSubstring("vpol.validate.kyverno.svc"), "refused by Kyverno, not Pod Security Admission")

		out, err = kube.Kubectl(ctx, namespace, "create", "deployment", "web", "--image=docker.io/library/busybox:1.37.0", "--", "sleep", "3600")
		Expect(err).NotTo(HaveOccurred(), "a Deployment is judged at admission (Kyverno's matchConditions): %s", out)
		Eventually(ctx, func() string {
			events, _ := kube.Kubectl(ctx, namespace, "get", "events", "--field-selector", "reason=FailedCreate", "-o", "jsonpath={.items[*].message}")
			return events
		}).WithTimeout(3*time.Minute).WithPolling(10*time.Second).Should(ContainSubstring("vpol.validate.kyverno.svc"), "the ReplicaSet's refused pod")
		out, err = kube.Kubectl(ctx, namespace, "delete", "deployment", "web", "--wait=true")
		Expect(err).NotTo(HaveOccurred(), out)

		// Kyverno unreachable: refused here (fail-closed), admitted in kube-system (excluded). Scaling it to zero would not
		// show it: a Kyverno stopped gracefully removes its own webhook configurations (seen on the sandbox); what fails
		// closed is a Kyverno that crashed, ran out of memory or lost its node, which leaves them in place. Its Service
		// is pointed at no pod instead, its Application paused first (Argo CD would put the Service back), as a person
		// would in an incident
		automated, err := kube.Kubectl(ctx, "argocd", "get", "application", "kyverno", "-o", "jsonpath={.spec.syncPolicy.automated}")
		Expect(err).NotTo(HaveOccurred(), automated)
		out, err = kube.Kubectl(ctx, "argocd", "patch", "application", "kyverno", "--type=json", "-p", `[{"op":"remove","path":"/spec/syncPolicy/automated"}]`)
		Expect(err).NotTo(HaveOccurred(), out)
		DeferCleanup(func(ctx SpecContext) {
			_, _ = kube.Kubectl(ctx, "argocd", "patch", "application", "kyverno", "--type=merge", "-p", fmt.Sprintf(`{"spec":{"syncPolicy":{"automated":%s}}}`, automated))
		}, NodeTimeout(time.Minute))
		restore := func(ctx context.Context) {
			_, _ = kube.Kubectl(ctx, "kyverno", "patch", "service", "kyverno-svc", "--type=json", "-p", `[{"op":"remove","path":"/spec/selector/homelab-unreachable"}]`)
		}
		DeferCleanup(func(ctx SpecContext) { restore(ctx) }, NodeTimeout(time.Minute))
		kept := append([]string{"run", "kept", "--image=docker.io/library/busybox:1.37.0", "--restart=Never"}, restrictedRun("kept")...)
		out, err = kube.Kubectl(ctx, namespace, append(kept, "--", "sleep", "3600")...)
		Expect(err).NotTo(HaveOccurred(), out)
		out, err = kube.Kubectl(ctx, "kyverno", "patch", "service", "kyverno-svc", "--type=json", "-p", `[{"op":"add","path":"/spec/selector/homelab-unreachable","value":"true"}]`)
		Expect(err).NotTo(HaveOccurred(), out)
		sleep(ctx, 10*time.Second) // the Service's endpoints follow the selector
		// A running pod's metadata still changes (finalizers, CloudNativePG's primary label); its spec does not
		out, err = kube.Kubectl(ctx, namespace, "label", "pod", "kept", "homelab-touched=true")
		Expect(err).NotTo(HaveOccurred(), "a metadata-only update was refused while Kyverno was down: %s", out)
		out, err = kube.Kubectl(ctx, namespace, "set", "image", "pod/kept", "kept=docker.io/library/busybox:1.36.1")
		Expect(err).To(HaveOccurred(), "a pod's image changed while Kyverno was down (fail-closed):\n%s", out)
		compliant := append([]string{"run", "compliant", "--image=docker.io/library/busybox:1.37.0", "--restart=Never"}, restrictedRun("compliant")...)
		out, err = kube.Kubectl(ctx, namespace, append(compliant, "--", "sleep", "300")...)
		Expect(err).To(HaveOccurred(), "a pod was admitted while Kyverno was down (fail-closed):\n%s", out)
		down := fmt.Sprint("kyverno-down-", time.Now().Unix())
		system := append([]string{"run", down, "--image=docker.io/library/busybox:1.37.0", "--restart=Never", "--dry-run=server", "-o", "name"}, restrictedRun(down)...)
		out, err = kube.Kubectl(ctx, "kube-system", append(system, "--", "true")...)
		Expect(err).NotTo(HaveOccurred(), "kube-system waits for Kyverno: %s", out)
		// The Deployment is accepted (not judged at admission); its pod waits for Kyverno
		Expect(kube.Apply(ctx, namespace, restrictedDeployment("after", "docker.io/library/busybox:1.37.0", "sleep", "3600"))).To(Succeed())

		// Back: the Deployment's controller retries, and its pod starts
		restore(ctx)
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, namespace, "get", "deployment", "after", "-o", "jsonpath={.status.availableReplicas}")
			return out
		}).WithTimeout(5*time.Minute).WithPolling(10*time.Second).Should(Equal("1"), "the refused pod never started once Kyverno answered")
	}, SpecTimeout(25*time.Minute))

	// Only Argo CD's application controller and an admin kubeconfig create a PolicyException: a service account that
	// RBAC lets create one is refused by the admission policy (system/kyverno/templates/exception-admission.yaml)
	It("guards PolicyExceptions", func(ctx SpecContext) {
		namespace := fmt.Sprint("policy-test-", time.Now().Unix(), "-x")
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, namespace)).To(Succeed()) }, NodeTimeout(5*time.Minute))
		Expect(kube.Apply(ctx, namespace, `{"apiVersion":"v1","kind":"List","items":[
			{"apiVersion":"v1","kind":"ServiceAccount","metadata":{"name":"writer"}},
			{"apiVersion":"rbac.authorization.k8s.io/v1","kind":"Role","metadata":{"name":"exceptions"},
			 "rules":[{"apiGroups":["policies.kyverno.io","kyverno.io"],"resources":["policyexceptions"],"verbs":["create","update","get"]}]},
			{"apiVersion":"rbac.authorization.k8s.io/v1","kind":"RoleBinding","metadata":{"name":"exceptions"},
			 "roleRef":{"apiGroup":"rbac.authorization.k8s.io","kind":"Role","name":"exceptions"},
			 "subjects":[{"kind":"ServiceAccount","name":"writer"}]}]}`)).To(Succeed())
		exception := fmt.Sprintf(`{"apiVersion":"policies.kyverno.io/v1","kind":"PolicyException","metadata":{"name":"probe","namespace":%q},
			"spec":{"policyRefs":[{"name":"require-run-as-nonroot","kind":"ValidatingPolicy"}],
			"matchConditions":[{"name":"pods","expression":"object.metadata.name == 'probe'"}]}}`, namespace)
		out, err := kube.KubectlStdin(ctx, exception, namespace, "create", "--as=system:serviceaccount:"+namespace+":writer", "-f", "-")
		Expect(err).To(HaveOccurred(), "a service account created a PolicyException:\n%s", out)
		Expect(out).To(ContainSubstring("policy-exception-admission"))
		out, err = kube.KubectlStdin(ctx, exception, namespace, "create", "-f", "-")
		Expect(err).NotTo(HaveOccurred(), "the admin kubeconfig was refused: %s", out)
		// Argo CD prunes in the foreground: the garbage collector's update removing the finalizer is let through
		out, err = kube.Kubectl(ctx, namespace, "delete", "policyexceptions.policies.kyverno.io", "probe", "--cascade=foreground", "--timeout=90s")
		Expect(err).NotTo(HaveOccurred(), "a PolicyException deleted in the foreground never went: %s", out)
	}, SpecTimeout(5*time.Minute))

	// The incident pause: an Application whose auto-sync an admin turns off stays off (the ApplicationSet ignores
	// /spec/syncPolicy/automated), and turning it back on resumes
	It("pauses one Application", func(ctx SpecContext) {
		var apps struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
			} `json:"items"`
		}
		kubectlJSON(ctx, &apps, "-n", "argocd", "get", "applications")
		Expect(apps.Items).NotTo(BeEmpty())
		app := apps.Items[0].Metadata.Name
		automated := func() string {
			out, _ := kube.Kubectl(ctx, "argocd", "get", "application", app, "-o", "jsonpath={.spec.syncPolicy.automated}")
			return out
		}
		before := automated()
		Expect(before).NotTo(BeEmpty(), "%s has no auto-sync to pause", app)
		DeferCleanup(func(ctx SpecContext) {
			_, _ = kube.Kubectl(ctx, "argocd", "patch", "application", app, "--type=merge", "-p", fmt.Sprintf(`{"spec":{"syncPolicy":{"automated":%s}}}`, before))
		}, NodeTimeout(time.Minute))
		out, err := kube.Kubectl(ctx, "argocd", "patch", "application", app, "--type=json", "-p", `[{"op":"remove","path":"/spec/syncPolicy/automated"}]`)
		Expect(err).NotTo(HaveOccurred(), out)
		// The ApplicationSet controller watches its Applications: without ignoreApplicationDifferences it puts
		// auto-sync back within seconds of the patch, well inside a minute
		Consistently(ctx, automated).WithTimeout(time.Minute).WithPolling(10*time.Second).Should(BeEmpty(), "the ApplicationSet turned auto-sync back on")
		out, err = kube.Kubectl(ctx, "argocd", "patch", "application", app, "--type=merge", "-p", fmt.Sprintf(`{"spec":{"syncPolicy":{"automated":%s}}}`, before))
		Expect(err).NotTo(HaveOccurred(), out)
		Expect(automated()).NotTo(BeEmpty())
	}, SpecTimeout(5*time.Minute))

	It("pod security admission", func(ctx SpecContext) {
		for _, ns := range []string{"excalidraw", "istio-system", "csi-hostpath"} {
			want := "baseline"
			if slices.Contains(privilegedNamespaces, ns) {
				want = "privileged"
			}
			label, err := kube.Kubectl(ctx, "kyverno", "get", "namespace", ns, "-o",
				`jsonpath={.metadata.labels.pod-security\.kubernetes\.io/enforce}`)
			Expect(err).NotTo(HaveOccurred())
			Expect(label).To(Equal(want), ns)
		}
		privileged := `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"privileged","namespace":"excalidraw"},` +
			`"spec":{"containers":[{"name":"c","image":"docker.io/library/busybox:1.37.0","securityContext":{"privileged":true}}]}}`
		cmd := groupCommand(ctx, "kubectl", "create", "--dry-run=server", "-f", "-")
		cmd.Stdin = strings.NewReader(privileged)
		out, err := cmd.CombinedOutput()
		Expect(err).To(HaveOccurred(), "a privileged pod was admitted in excalidraw:\n%s", out)
		Expect(string(out)).To(ContainSubstring("violates PodSecurity"))
	}, SpecTimeout(5*time.Minute))

	// The reports controller keeps its leader Lease: at its memory limit it stalled, missed the Lease renewal and
	// exited, again and again, and reports came late or never (system/kyverno/values.yaml)
	It("reports controller stays up", func(ctx SpecContext) {
		pod := `jsonpath={.items[0].status.containerStatuses[0].restartCount} {.items[0].status.containerStatuses[0].ready}`
		state := func() string {
			out, err := kube.Kubectl(ctx, "kyverno", "get", "pod", "-l", "app.kubernetes.io/component=reports-controller", "-o", pod)
			Expect(err).NotTo(HaveOccurred())
			return out
		}
		before := state()
		Expect(strings.HasSuffix(before, " true")).To(BeTrue(), "the reports controller is not ready: %s", before)
		sleep(ctx, 2*time.Minute)
		Expect(state()).To(Equal(before), "the reports controller restarted (restart count, ready)")
	}, SpecTimeout(10*time.Minute))

	// A pod admitted before a policy's webhook existed (a fresh cluster's first sync, a new policy) is judged by the
	// background scan, whose requests the policies' admission conditions (pods-only, spec-changes-only) must not skip:
	// a probe policy with the same conditions, created after the pod, reports it
	It("judges running pods in the background", func(ctx SpecContext) {
		namespace := fmt.Sprint("policy-test-", time.Now().Unix(), "-bg")
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, namespace)).To(Succeed()) }, NodeTimeout(5*time.Minute))
		out, err := kube.Kubectl(ctx, namespace, append(append([]string{"run", "old", "--image=docker.io/library/busybox:1.37.0", "--restart=Never"}, restrictedRun("old")...), "--", "sleep", "3600")...)
		Expect(err).NotTo(HaveOccurred(), out)
		conditions, err := kube.Kubectl(ctx, "", "get", "validatingpolicy", "require-run-as-nonroot", "-o", "jsonpath={.spec.matchConditions}")
		Expect(err).NotTo(HaveOccurred(), conditions)
		Expect(conditions).To(ContainSubstring("pods-only"))
		probe := fmt.Sprintf(`{"apiVersion":"policies.kyverno.io/v1beta1","kind":"ValidatingPolicy","metadata":{"name":%q},
			"spec":{"validationActions":["Audit"],"evaluation":{"background":{"enabled":true}},
			"matchConstraints":{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":%q}},
			 "resourceRules":[{"apiGroups":[""],"apiVersions":["v1"],"operations":["CREATE","UPDATE"],"resources":["pods"]}]},
			"matchConditions":%s,"validations":[{"expression":"false","message":"background probe"}]}}`, namespace, namespace, conditions)
		Expect(kube.Apply(ctx, "", probe)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) {
			_, _ = kube.Kubectl(ctx, "", "delete", "validatingpolicy", namespace, "--ignore-not-found")
		}, NodeTimeout(time.Minute))
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, namespace, "get", "policyreports.wgpolicyk8s.io",
				"-o", `jsonpath={range .items[*].results[?(@.result=="fail")]}{.policy}{"\n"}{end}`)
			return out
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(ContainSubstring(namespace), "the background scan never judged a pod admitted before its policy")
	}, SpecTimeout(10*time.Minute))

	It("reports", func(ctx SpecContext) {
		// No repository workload fails. Every PolicyException applies before its workloads
		// (a sync wave below theirs, scripts/check-policy), so no pod is admitted before the exception that excuses it.
		// k3s's own pods (kube-system) are not the repository's, nor the specs' fixtures (TrivyOperator's old alpine,
		// left by a run cut by a timeout, until that spec deletes it; Logs' and PolicyAlerts' sample pods); passes leave
		// no report, so the pods judged are counted from the pods themselves
		type meta struct {
			Namespace string `json:"namespace"`
			UID       string `json:"uid"`
		}
		var pods struct {
			Items []struct {
				Metadata meta `json:"metadata"`
			} `json:"items"`
		}
		outside := func(namespace string) bool {
			return namespace == "kube-system" || namespace == logsNamespace || strings.HasPrefix(namespace, "policy-test-") ||
				strings.HasPrefix(namespace, "policy-alert-") || strings.HasPrefix(namespace, "trivy-test-")
		}
		kubectlJSON(ctx, &pods, "get", "pods", "-A")
		judged := map[string]bool{}
		for _, p := range pods.Items {
			if !outside(p.Metadata.Namespace) {
				judged[p.Metadata.UID] = true
			}
		}
		var reports struct {
			Items []struct {
				Metadata meta `json:"metadata"`
				Scope    struct {
					Kind string `json:"kind"`
					Name string `json:"name"`
					UID  string `json:"uid"`
				} `json:"scope"`
				Results []struct {
					Policy string `json:"policy"`
					Result string `json:"result"`
				} `json:"results"`
			} `json:"items"`
		}
		kubectlJSON(ctx, &reports, "get", "policyreports.wgpolicyk8s.io", "-A")
		var failing []string
		for _, r := range reports.Items {
			if r.Scope.Kind != "Pod" || !judged[r.Scope.UID] {
				continue
			}
			for _, res := range r.Results {
				if res.Result == "fail" {
					failing = append(failing, fmt.Sprintf("%s/%s: %s", r.Metadata.Namespace, r.Scope.Name, res.Policy))
				}
			}
		}
		GinkgoWriter.Printf("judged %d of %d pods\n", len(judged), len(pods.Items))
		Expect(failing).To(BeEmpty(), "workloads failing Kyverno's policies (a fix or a PolicyException is missing)")
	}, SpecTimeout(15*time.Minute))
})
