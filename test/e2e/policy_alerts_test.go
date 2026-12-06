package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// rulerAlerts returns the labels of the alerts Loki's ruler holds active (its Prometheus-compatible API)
func rulerAlerts(ctx context.Context) ([]map[string]string, error) {
	out, err := kube.Kubectl(ctx, "loki", "get", "--raw", "/api/v1/namespaces/loki/services/loki:3100/proxy/prometheus/api/v1/alerts")
	if err != nil {
		return nil, err
	}
	var res struct {
		Data struct {
			Alerts []struct {
				Labels map[string]string `json:"labels"`
			} `json:"alerts"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return nil, err
	}
	labels := make([]map[string]string, 0, len(res.Data.Alerts))
	for _, a := range res.Data.Alerts {
		labels = append(labels, a.Labels)
	}
	return labels, nil
}

// A new failure in Kyverno's reports alerts once for its top owner, a rollout's new pod keeps the same alert, and a
// pod gone at once still alerts from its admission event (G1,
// docs/superpowers/specs/2026-11-27-policy-report-alert-design.md)
var _ = Describe("PolicyAlerts", Label("sandbox", "policy-alerts"), func() {
	It("alerts once per owner, and for a pod gone at once", func(ctx SpecContext) {
		waitForDeployment(ctx, "kyverno", "kyverno-admission-controller")
		namespace := fmt.Sprint("policy-alert-", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		// The spec deletes it itself at the end; this covers a failure before that
		DeferCleanup(func(ctx SpecContext) {
			out, err := kube.Kubectl(ctx, "", "delete", "namespace", namespace, "--ignore-not-found", "--wait=false")
			Expect(err).NotTo(HaveOccurred(), out)
		}, NodeTimeout(5*time.Minute))

		// fired returns the alerts of that name in the namespace that Prometheus or Loki's ruler holds firing (not
		// Alertmanager's view: it mutes warnings at night); a failed query is an error for the polling to retry
		fired := func(name string) ([]map[string]string, error) {
			all, err := prometheusQuery(ctx, fmt.Sprintf(`ALERTS{alertname=%q,alertstate="firing"}`, name))
			if err != nil {
				return nil, err
			}
			ruler, err := rulerAlerts(ctx)
			if err != nil {
				return nil, err
			}
			var found []map[string]string
			for _, a := range append(all, ruler...) {
				if a["alertname"] == name && a["namespace"] == namespace {
					found = append(found, a)
				}
			}
			return found, nil
		}
		owner := func(a map[string]string) string { return a["owner_kind"] + "/" + a["owner_name"] + " " + a["policy"] }

		// Kyverno refuses what breaks its own policies (12b-3a), so the failure comes from a probe policy of the spec's
		// own, in Audit and for this namespace only: every pod here lacks the label it asks for
		probe := "policy-alerts-probe"
		Expect(kube.Apply(ctx, "", fmt.Sprintf(`{"apiVersion":"policies.kyverno.io/v1beta1","kind":"ValidatingPolicy","metadata":{"name":%q},
			"spec":{"validationActions":["Audit"],"failurePolicy":"Ignore",
			"matchConstraints":{"resourceRules":[{"apiGroups":[""],"apiVersions":["v1"],"operations":["CREATE","UPDATE"],"resources":["pods"]}]},
			"matchConditions":[{"name":"this-namespace","expression":"request.namespace == '%s'"}],
			"validations":[{"expression":"has(object.metadata.labels) && 'policy-alerts-pass' in object.metadata.labels","message":"probe"}]}}`, probe, namespace))).To(Succeed())
		DeferCleanup(func(ctx SpecContext) {
			_, _ = kube.Kubectl(ctx, "", "delete", "validatingpolicies.policies.kyverno.io", probe, "--ignore-not-found")
		}, NodeTimeout(time.Minute))
		sleep(ctx, 15*time.Second) // Kyverno registers the policy's webhook

		// A Deployment failing the probe: one alert, for the Deployment, none per pod or ReplicaSet
		Expect(kube.Apply(ctx, namespace, restrictedDeployment("web", "docker.io/library/busybox:1.37.0", "sleep", "3600"))).To(Succeed())
		Eventually(ctx, func() ([]map[string]string, error) {
			return prometheusQuery(ctx, fmt.Sprintf(`kyverno:policy_result:owner{namespace=%q,owner_kind="Deployment",owner_name="web",policy=%q}`, namespace, probe))
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(HaveLen(1), "no result for the Deployment")
		owners := func(name string) ([]string, error) {
			alerts, err := fired(name)
			var keys []string
			for _, a := range alerts {
				keys = append(keys, owner(a))
			}
			return keys, err
		}
		var before []string
		Eventually(ctx, func() ([]string, error) {
			var err error
			before, err = owners("PolicyReportFail")
			return before, err
		}).WithTimeout(5 * time.Minute).WithPolling(15 * time.Second).Should(ContainElement("Deployment/web " + probe))
		Expect(before).To(HaveEach(HavePrefix("Deployment/web ")), "an alert named a pod or ReplicaSet")

		// A new pod (a new name) is the same failure
		old, err := kube.Kubectl(ctx, namespace, "get", "pod", "-l", "app=web", "-o", "jsonpath={.items[0].metadata.name}")
		Expect(err).NotTo(HaveOccurred(), old)
		out, err := kube.Kubectl(ctx, namespace, "delete", "pod", old, "--wait=false")
		Expect(err).NotTo(HaveOccurred(), out)
		Eventually(ctx, func() ([]map[string]string, error) {
			return prometheusQuery(ctx, fmt.Sprintf(`kyverno_policyreport_result{namespace=%q,kind="Pod",name!=%q,policy=%q}`, namespace, old, probe))
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).ShouldNot(BeEmpty(), "the new pod was not reported")
		Consistently(ctx, func() ([]string, error) { return owners("PolicyReportFail") }).WithTimeout(90*time.Second).WithPolling(15*time.Second).Should(ConsistOf(before), "the new pod changed the alerts")

		// A pod that exits at once alerts from its admission event
		brief := append([]string{"run", "brief", "--image=docker.io/library/busybox:1.37.0", "--restart=Never"}, restrictedRun("brief")...)
		out, err = kube.Kubectl(ctx, namespace, append(brief, "--", "true")...)
		Expect(err).NotTo(HaveOccurred(), out)
		Eventually(ctx, func() ([]string, error) {
			alerts, err := fired("PolicyViolationEvent")
			var kinds []string
			for _, a := range alerts {
				kinds = append(kinds, a["kind"]+" "+a["policy"])
			}
			return kinds, err
		}).WithTimeout(5 * time.Minute).WithPolling(15 * time.Second).Should(ContainElement("Pod " + probe))

		// Gone with its namespace
		Expect(kube.DeleteNamespace(ctx, namespace)).To(Succeed())
		Eventually(ctx, func() ([]map[string]string, error) {
			return prometheusQuery(ctx, fmt.Sprintf(`kyverno_policyreport_result{namespace=%q}`, namespace))
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(BeEmpty(), "the reports' series outlived the namespace")
	}, SpecTimeout(25*time.Minute))
})
