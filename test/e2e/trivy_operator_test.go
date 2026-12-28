package e2e

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	"github.com/duongle-steven/homelab/test/internal/registry"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// A workload with no report is touched first after rescanAfter, then every rescanEvery
const (
	rescanAfter = 10 * time.Minute
	rescanEvery = 5 * time.Minute
)

// rescanTimer says when to touch a workload the operator has not reported
type rescanTimer struct{ next time.Time }

// due is true at most once per rescanEvery, from next on
func (r *rescanTimer) due(now time.Time) bool {
	if now.Before(r.next) {
		return false
	}
	r.next = now.Add(rescanEvery)
	return true
}

// In the sandbox: the operator reports running images, an image with a known fixable CRITICAL CVE raises
// ImageCriticalVulnerability's expression, and no other workload has an unaccepted CRITICAL finding
var _ = Describe("TrivyOperator", Label("sandbox", "testbed", "trivy-operator"), func() {
	It("reports images and raises the CRITICAL alerts", func(ctx SpecContext) {
		waitForDeployment(ctx, "trivy-operator", "trivy-operator")

		reported := func(namespace string) bool {
			out, err := kube.Kubectl(ctx, namespace, "get", "vulnerabilityreports.aquasecurity.github.io",
				"-o", "jsonpath={.items[*].report.summary.criticalCount}")
			return err == nil && strings.TrimSpace(out) != ""
		}
		// The operator sometimes drops a workload for good: its controllers (one per kind) share buffered channels for scan
		// requests and results (pkg/vulnerabilityreport/controller/workload.go, 0.36.1 and 0.37.0), so one can take
		// another's "done" instead of its own "over the limit, try again". An update event queues the workload again:
		// every wait below touches what has had no report for 10 minutes, and again every 5 minutes until it has
		// one: the operator also gives up on a workload whose scan a registry refused, and one touch alone fell inside
		// eight minutes of refusals (v0.14.0-rc.2, 2026-12-28). excalidraw: its ReplicaSets, which the operator scans (a
		// just dev-fresh failed here on it, 14g)
		excalidraw := rescanTimer{next: time.Now().Add(rescanAfter)}
		Eventually(ctx, func() bool {
			if reported("excalidraw") {
				return true
			}
			if excalidraw.due(time.Now()) {
				GinkgoWriter.Printf("excalidraw still has no report: touching its ReplicaSets\n")
				if out, err := kube.Kubectl(ctx, "excalidraw", "annotate", "replicaset", "--all",
					fmt.Sprint("homelab/trivy-rescan=", time.Now().Unix()), "--overwrite"); err != nil {
					GinkgoWriter.Printf("touching excalidraw failed: %v %s\n", err, out)
				}
			}
			return false
		}).WithTimeout(45*time.Minute).WithPolling(30*time.Second).Should(BeTrue(), "no vulnerability report for excalidraw")

		// A run cut by a timeout skips its cleanup: its old alpine would fail this spec and Policy
		leftovers, err := kube.Kubectl(ctx, "trivy-operator", "get", "namespaces", "-o", "name")
		Expect(err).NotTo(HaveOccurred())
		for _, ns := range strings.Fields(leftovers) {
			if strings.HasPrefix(ns, "namespace/trivy-test-") {
				_, _ = kube.Kubectl(ctx, "trivy-operator", "delete", ns, "--wait=false")
			}
		}

		// alpine 3.14.0: four CRITICAL CVEs with a fix (CVE-2021-36159, CVE-2021-3711). The node and the scan both pull it
		namespace := fmt.Sprint("trivy-test-", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, namespace)).To(Succeed()) }, NodeTimeout(5*time.Minute))
		out, err := kube.Kubectl(ctx, namespace, append(append([]string{"run", "old-alpine", "--image=" + officialImage(ctx, "alpine:3.14.0"), "--restart=Never"}, restrictedRun("old-alpine")...), "--", "sleep", "3600")...)
		Expect(err).NotTo(HaveOccurred(), out)
		// The alerts' own expressions, as deployed
		get := func(args ...string) string {
			out, err := kube.Kubectl(ctx, "trivy-operator", args...)
			Expect(err).NotTo(HaveOccurred(), out)
			return out
		}
		alert := func(name string) string {
			return get("get", "prometheusrules.monitoring.coreos.com", "trivy-operator", "-o", `jsonpath={.spec.groups[0].rules[?(@.alert=="`+name+`")].expr}`)
		}
		fixed, unfixed := alert("ImageCriticalVulnerability"), alert("ImageCriticalVulnerabilityUnfixed")
		oldAlpine := rescanTimer{next: time.Now().Add(rescanAfter)}
		Eventually(ctx, func() bool {
			found, err := prometheusQuery(ctx, fixed)
			if err != nil {
				return false
			}
			for _, m := range found {
				if m["namespace"] == namespace {
					return true
				}
			}
			if !reported(namespace) && oldAlpine.due(time.Now()) {
				GinkgoWriter.Printf("old-alpine still has no report: touching it\n")
				if out, err := kube.Kubectl(ctx, namespace, "annotate", "pod", "old-alpine",
					fmt.Sprint("homelab/trivy-rescan=", time.Now().Unix()), "--overwrite"); err != nil {
					GinkgoWriter.Printf("touching old-alpine failed: %v %s\n", err, out)
				}
			}
			return false
		}).WithTimeout(30*time.Minute).WithPolling(30*time.Second).Should(BeTrue(), func() string {
			// Where it stopped: the pod's pull, or the operator's scan and its report
			pod, _ := kube.Kubectl(ctx, namespace, "get", "pod", "old-alpine", "-o", "jsonpath={.status.phase} {.status.containerStatuses[0].state}")
			reports, _ := kube.Kubectl(ctx, namespace, "get", "vulnerabilityreports.aquasecurity.github.io", "-o", "jsonpath={range .items[*]}{.metadata.name} critical={.report.summary.criticalCount}{\"\\n\"}{end}")
			return fmt.Sprintf("ImageCriticalVulnerability's expression does not see alpine 3.14.0 in %s; pod: %s; reports: %s", namespace, pod, reports)
		})

		// Every running workload scanned first: a clean baseline over half the workloads proves nothing.
		// The operator sometimes drops a workload, silently (above; ImageScanMissing fires for it in 6 hours):
		// one still unscanned after 10 minutes is touched, and its update event queues its scan. So an operator that
		// scans a workload only after an update passes here; production's alert still catches it
		missing := alert("ImageScanMissing")
		var unscanned []string
		timers := map[string]*rescanTimer{}
		Eventually(ctx, func() bool {
			found, err := prometheusQuery(ctx, missing)
			if err != nil {
				return false
			}
			unscanned = nil
			for _, m := range found {
				workload := m["namespace"] + "/" + m["resource_name"]
				unscanned = append(unscanned, workload)
				if timers[workload] == nil {
					timers[workload] = &rescanTimer{next: time.Now().Add(rescanAfter)}
				}
				if !timers[workload].due(time.Now()) {
					continue
				}
				for _, kind := range []string{"replicaset", "statefulset", "daemonset"} {
					if m[kind] != "" {
						GinkgoWriter.Printf("%s still has no report: touching its %s\n", workload, kind)
						if out, err := kube.Kubectl(ctx, m["namespace"], "annotate", kind, m[kind],
							fmt.Sprint("homelab/trivy-rescan=", time.Now().Unix()), "--overwrite"); err != nil {
							GinkgoWriter.Printf("touching %s failed: %v %s\n", workload, err, out)
						}
					}
				}
			}
			return len(unscanned) == 0
		}).WithTimeout(30*time.Minute).WithPolling(30*time.Second).Should(BeTrue(), func() string {
			return fmt.Sprintf("running workloads with no vulnerability report (ImageScanMissing's expression): %v", unscanned)
		})

		// The baseline: every other CRITICAL finding is fixed by a bump or accepted (system/trivy-operator/values.yaml).
		// The operator applies its ignore file only to new scans, and rescans a report only when it is a day old
		// (OPERATOR_SCANNER_REPORT_TTL): a report scanned before the operator's start is deleted, so it is scanned again
		// under the current settings
		started := get("get", "pods", "-l", "app.kubernetes.io/name=trivy-operator", "-o", "jsonpath={.items[0].status.startTime}")
		operatorStart, err := time.Parse(time.RFC3339, started)
		Expect(err).NotTo(HaveOccurred())
		rescanned := map[string]bool{}
		deleted := map[string][2]string{} // workload: its namespace and report selector, until scanned again
		var settled time.Time             // a new report reaches Prometheus at the next scrape
		var open []string
		Eventually(ctx, func() bool {
			open = nil
			for _, expr := range []string{fixed, unfixed} {
				found, err := prometheusQuery(ctx, expr)
				if err != nil {
					return false
				}
				for _, m := range found {
					if m["namespace"] == namespace {
						continue
					}
					workload := m["namespace"] + "/" + m["resource_name"]
					open = append(open, fmt.Sprintf("%s %s (%s)", workload, m["image_repository"], map[bool]string{true: "fix", false: "no fix"}[expr == fixed]))
					if rescanned[workload] {
						continue
					}
					rescanned[workload] = true
					selector := "trivy-operator.resource.name=" + m["resource_name"]
					created, err := kube.Kubectl(ctx, m["namespace"], "get", "vulnerabilityreports.aquasecurity.github.io", "-l", selector,
						"-o", "jsonpath={.items[*].metadata.creationTimestamp}")
					if err != nil {
						continue
					}
					for _, c := range strings.Fields(created) {
						if at, err := time.Parse(time.RFC3339, c); err == nil && at.Before(operatorStart) {
							GinkgoWriter.Printf("%s was scanned before the operator's start: scanning it again\n", workload)
							_, _ = kube.Kubectl(ctx, m["namespace"], "delete", "vulnerabilityreports.aquasecurity.github.io", "-l", selector)
							deleted[workload] = [2]string{m["namespace"], selector}
							break
						}
					}
				}
			}
			// A deleted report hides its findings until the new scan: wait for it
			for workload, d := range deleted {
				out, err := kube.Kubectl(ctx, d[0], "get", "vulnerabilityreports.aquasecurity.github.io",
					"-l", d[1], "-o", "jsonpath={.items[*].metadata.name}")
				if err != nil || strings.TrimSpace(out) == "" {
					open = append(open, workload+" (being scanned again)")
					continue
				}
				delete(deleted, workload)
				settled = time.Now().Add(2 * time.Minute)
			}
			return len(open) == 0 && time.Now().After(settled)
		}).WithTimeout(30*time.Minute).WithPolling(30*time.Second).Should(BeTrue(), func() string {
			return fmt.Sprintf("CRITICAL findings neither fixed nor accepted: %v", open)
		})
	}, SpecTimeout(60*time.Minute))
})

// officialImage is a Docker Hub official image on a registry that serves this address now: Docker Hub, mirror.gcr.io and
// Amazon's copy each refused GitHub's shared addresses once (14i, #311)
func officialImage(ctx context.Context, image string) string {
	GinkgoHelper()
	reference, err := registry.Official(ctx, image)
	Expect(err).NotTo(HaveOccurred())
	return reference
}
