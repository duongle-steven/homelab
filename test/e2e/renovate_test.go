package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Renovate runs on GitHub Actions; the cluster's CronJob renovate-watch only reads its workflow from GitHub's public
// API (docs/how-to/operate/renovate.md). A Job from its template reaches GitHub through the egress policy with lab's
// image and parses the answer. It watches checks.yaml here: renovate.yaml exists on the default branch only once
// merged, while checks.yaml always does (a stale verdict fails the Job, which is fine: the line proves the read)
var _ = Describe("RenovateWatch", Label("sandbox", "renovate"), func() {
	It("reads a workflow's state from GitHub", func(ctx SpecContext) {
		out, err := kube.Kubectl(ctx, "renovate", "get", "cronjob", "renovate-watch", "--output", "json")
		Expect(err).NotTo(HaveOccurred(), out)
		var cron struct {
			Spec struct {
				JobTemplate struct {
					Spec map[string]any `json:"spec"`
				} `json:"jobTemplate"`
			} `json:"spec"`
		}
		Expect(json.Unmarshal([]byte(out), &cron)).To(Succeed())
		spec := cron.Spec.JobTemplate.Spec
		container := spec["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)
		args := container["args"].([]any)
		for i, a := range args {
			if a == "renovate.yaml" {
				args[i] = "checks.yaml"
			}
		}
		Expect(args).To(ContainElement("checks.yaml"))
		spec["backoffLimit"] = 0
		job := fmt.Sprintf("renovate-watch-test-%d", time.Now().Unix())
		manifest, err := json.Marshal(map[string]any{
			"apiVersion": "batch/v1", "kind": "Job",
			"metadata": map[string]any{"name": job, "namespace": "renovate"},
			"spec":     spec,
		})
		Expect(err).NotTo(HaveOccurred())
		out, err = kube.KubectlStdin(ctx, string(manifest), "renovate", "create", "-f", "-")
		Expect(err).NotTo(HaveOccurred(), out)
		DeferCleanup(func(ctx SpecContext) {
			_, _ = kube.Kubectl(ctx, "renovate", "delete", "job", job, "--ignore-not-found")
		}, NodeTimeout(time.Minute))

		Eventually(ctx, func() string {
			state, _ := kube.Kubectl(ctx, "renovate", "get", "job", job, "--output",
				`jsonpath={.status.conditions[?(@.status=="True")].type}`)
			return state
		}).WithTimeout(5 * time.Minute).WithPolling(5 * time.Second).Should(Or(ContainSubstring("Complete"), ContainSubstring("Failed")))
		logs, err := kube.Kubectl(ctx, "renovate", "logs", "job/"+job, "--tail=-1")
		Expect(err).NotTo(HaveOccurred())
		GinkgoWriter.Println(strings.TrimSpace(logs))
		// The watch asks GitHub anonymously, 60 requests an hour per address, and GitHub's runners share theirs: an answer
		// that the limit is used up says the pod reached GitHub, and nothing about the watch
		if strings.Contains(logs, "403 Forbidden") && strings.Contains(logs, "API rate limit exceeded") {
			Skip("GitHub's anonymous rate limit is used up for this address")
		}
		Expect(logs).To(MatchRegexp(`(?m)^workflow checks\.yaml: active, last success \S+`))
	})
})
