package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// prometheusQuery runs an instant query through a port-forward to Prometheus (kube.ServiceGet) and returns each result's labels.
func prometheusQuery(ctx context.Context, query string) ([]map[string]string, error) {
	out, err := kube.ServiceGet(ctx, "monitoring-system", "monitoring-system-kube-pro-prometheus", 9090, "/api/v1/query?query="+url.QueryEscape(query))
	if err != nil {
		return nil, err
	}
	var res struct {
		Data struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return nil, err
	}
	metrics := make([]map[string]string, 0, len(res.Data.Result))
	for _, r := range res.Data.Result {
		metrics = append(metrics, r.Metric)
	}
	return metrics, nil
}

// Prometheus finds the control-plane nodes itself (ScrapeConfig, node discovery): no address list to keep in step
var _ = Describe("MonitoringControlPlaneTargets", Label("sandbox", "testbed", "monitoring"), func() {
	It("scrapes every control-plane job", func(ctx SpecContext) {
		jobs := []string{"kube-controller-manager", "kube-scheduler", "kube-etcd", "kube-proxy"}
		Eventually(ctx, func() bool {
			metrics, err := prometheusQuery(ctx, `count by (job) (up{job=~"kube-controller-manager|kube-scheduler|kube-etcd|kube-proxy"} == 1)`)
			if err != nil {
				return false
			}
			found := map[string]bool{}
			for _, m := range metrics {
				found[m["job"]] = true
			}
			for _, job := range jobs {
				if !found[job] {
					GinkgoWriter.Printf("no target up for job %s\n", job)
					return false
				}
			}
			return true
		}).WithTimeout(5*time.Minute).WithPolling(30*time.Second).Should(BeTrue(), "control-plane jobs have no target up")
	}, SpecTimeout(10*time.Minute))
})

// k3s's kubelet port serves the whole process's metrics: the kubelet job drops the API server's, etcd's, the
// workqueues' and the scheduler's (their own jobs keep them), and keeps its own
var _ = Describe("MonitoringKubeletOwnMetrics", Label("sandbox", "testbed", "monitoring"), func() {
	It("keeps only the kubelet's metrics in its job", func(ctx SpecContext) {
		present := func(query string) bool {
			metrics, err := prometheusQuery(ctx, "count("+query+")")
			return err == nil && len(metrics) > 0
		}
		Eventually(ctx, func() bool {
			return present(`kubelet_running_pods{job="kubelet"}`) && present(`apiserver_request_total{job="apiserver"}`)
		}).WithTimeout(5*time.Minute).WithPolling(30*time.Second).Should(BeTrue(), "the kubelet or apiserver job has no series")
		Eventually(ctx, func() bool {
			return present(`{job="kubelet", __name__=~"(apiserver|etcd|workqueue|scheduler)_.+"}`)
		}).WithTimeout(5*time.Minute).WithPolling(30*time.Second).Should(BeFalse(), "the kubelet job still stores other components' metrics")
	}, SpecTimeout(12*time.Minute))
})

// ClusterShutdownMarkerStuck reads the marker's metric: the rule loaded, and kube-state-metrics exports the ConfigMap
var _ = Describe("MonitoringClusterShutdownMarker", Label("sandbox", "testbed", "monitoring"), func() {
	It("exports the shutdown marker", func(ctx SpecContext) {
		Eventually(ctx, func() bool {
			rules, err := kube.ServiceGet(ctx, "monitoring-system", "monitoring-system-kube-pro-prometheus", 9090, "/api/v1/rules?type=alert")
			return err == nil && strings.Contains(rules, "ClusterShutdownMarkerStuck")
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(BeTrue(), "the alert is not loaded")

		_, err := kube.Kubectl(ctx, "kube-system", "create", "configmap", "cluster-shutdown", "--from-literal=replicas=1")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func(ctx SpecContext) {
			_, err := kube.Kubectl(ctx, "kube-system", "delete", "configmap", "cluster-shutdown", "--ignore-not-found")
			Expect(err).NotTo(HaveOccurred())
		}, NodeTimeout(time.Minute))
		Eventually(ctx, func() bool {
			metrics, err := prometheusQuery(ctx, `kube_configmap_created{namespace="kube-system",configmap="cluster-shutdown"}`)
			return err == nil && len(metrics) > 0
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(BeTrue(), "the marker's metric never appeared")
	}, SpecTimeout(15*time.Minute))
})

// Alertmanager's replicas form one cluster (each gossips silences and what it sent), and their silences outlive a
// restart of every replica (a volume, not emptyDir): production's first day lost both with one node and one power cut.
// On production it deletes all three at once (kubectl delete ignores the PDB): alerts wait for them, about a minute,
// and Prometheus resends
var _ = Describe("MonitoringHA", Serial, Label("sandbox", "production", "monitoring"), func() {
	It("clusters Alertmanager and keeps its silences across a restart", func(ctx SpecContext) {
		const ns, sts = "monitoring-system", "alertmanager-monitoring-system-kube-pro-alertmanager"
		replicas, err := kube.Kubectl(ctx, ns, "get", "alertmanagers.monitoring.coreos.com", "-o", "jsonpath={.items[0].spec.replicas}")
		Expect(err).NotTo(HaveOccurred(), replicas)
		Expect(strings.TrimSpace(replicas)).NotTo(BeElementOf("", "1"), "Alertmanager runs one replica")
		amtool := func(ctx context.Context, args ...string) (string, error) {
			return kube.Kubectl(ctx, ns, append([]string{"exec", sts + "-0", "-c", "alertmanager", "--", "amtool",
				"--alertmanager.url=http://localhost:9093"}, args...)...)
		}
		Eventually(ctx, func() string {
			metrics, _ := prometheusQuery(ctx, `min(alertmanager_cluster_members{namespace="monitoring-system"}) == `+strings.TrimSpace(replicas))
			if len(metrics) == 0 {
				return "not every replica sees " + strings.TrimSpace(replicas) + " members"
			}
			return ""
		}).WithTimeout(5 * time.Minute).WithPolling(15 * time.Second).Should(BeEmpty())

		comment := fmt.Sprint("MonitoringHA ", time.Now().UnixNano())
		id, err := amtool(ctx, "silence", "add", "alertname=MonitoringHAProbe", "--duration=1h", "--author=e2e", "--comment="+comment)
		Expect(err).NotTo(HaveOccurred(), id)
		id = strings.TrimSpace(id)
		DeferCleanup(func(ctx SpecContext) { _, _ = amtool(ctx, "silence", "expire", id) }, NodeTimeout(time.Minute))

		out, err := kube.Kubectl(ctx, ns, "delete", "pod", "-l", "app.kubernetes.io/name=alertmanager", "--wait")
		Expect(err).NotTo(HaveOccurred(), out)
		out, err = kube.Kubectl(ctx, ns, "rollout", "status", "statefulset/"+sts, "--timeout=10m")
		Expect(err).NotTo(HaveOccurred(), out)
		Eventually(ctx, func() string {
			silences, _ := amtool(ctx, "silence", "query", "-q", "alertname=MonitoringHAProbe")
			return silences
		}).WithTimeout(3*time.Minute).WithPolling(10*time.Second).Should(ContainSubstring(id), "the silence did not outlive the restart")
	}, SpecTimeout(20*time.Minute))
})
