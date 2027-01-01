package e2e

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// ciRepo creates repository ci/<name> on Forgejo (as its site admin) with files on its default branch, one commit
// each, and deletes it when the spec ends; it returns the last commit's sha
func ciRepo(ctx context.Context, name string, files map[string]string) string {
	GinkgoHelper()
	Expect(forgejoAs(ctx, "", "POST", "/orgs/ci/repos", map[string]any{"name": name, "auto_init": true, "private": true, "default_branch": "main"}, nil)).
		To(Equal(http.StatusCreated))
	DeferCleanup(func(ctx SpecContext) { forgejoAs(ctx, "", "DELETE", "/repos/ci/"+name, nil, nil) }, NodeTimeout(time.Minute))
	var sha string
	for path, content := range files {
		sha = ciCommit(ctx, name, "main", "", path, content)
	}
	return sha
}

// ciCommit adds a new file (Forgejo refuses one that exists) to ci/<name> on branch (creating newBranch from it when newBranch is set) and returns the commit
func ciCommit(ctx context.Context, name, branch, newBranch, path, content string) string {
	GinkgoHelper()
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	body := map[string]any{"content": base64.StdEncoding.EncodeToString([]byte(content)), "message": "add " + path, "branch": branch}
	if newBranch != "" {
		body["new_branch"] = newBranch
	}
	Expect(forgejoAs(ctx, "", "POST", "/repos/ci/"+name+"/contents/"+path, body, &out)).To(Equal(http.StatusCreated))
	return out.Commit.SHA
}

// ciWorkflow waits for the Workflow the Sensor made for repository ci/<name> at sha to end, and returns its phase and
// the push step's digest output ("" when nothing was pushed)
func ciWorkflow(ctx context.Context, name, sha string) (phase, digest string) {
	GinkgoHelper()
	return ciWorkflowFor(ctx, name, sha, "")
}

// ciWorkflowFor is ciWorkflow for one event (push, pull_request), or any when event is ""
func ciWorkflowFor(ctx context.Context, name, sha, event string) (phase, digest string) {
	GinkgoHelper()
	Eventually(ctx, func() bool {
		out, err := kube.Kubectl(ctx, "ci", "get", "workflows.argoproj.io", "-o", "json")
		if err != nil {
			return false
		}
		var list struct {
			Items []struct {
				Spec struct {
					Arguments struct {
						Parameters []struct{ Name, Value string } `json:"parameters"`
					} `json:"arguments"`
				} `json:"spec"`
				Status struct {
					Phase string                    `json:"phase"`
					Nodes map[string]map[string]any `json:"nodes"`
				} `json:"status"`
			} `json:"items"`
		}
		if json.Unmarshal([]byte(out), &list) != nil {
			return false
		}
		for _, w := range list.Items {
			args := map[string]string{}
			for _, p := range w.Spec.Arguments.Parameters {
				args[p.Name] = p.Value
			}
			if args["repo"] != "ci/"+name || args["sha"] != sha || (event != "" && args["event"] != event) {
				continue
			}
			switch w.Status.Phase {
			case "Succeeded", "Failed", "Error":
				phase = w.Status.Phase
				for _, node := range w.Status.Nodes {
					if node["templateName"] != "push" {
						continue
					}
					outputs, _ := node["outputs"].(map[string]any)
					params, _ := outputs["parameters"].([]any)
					for _, p := range params {
						if m, _ := p.(map[string]any); m["name"] == "digest" {
							digest, _ = m["value"].(string)
						}
					}
				}
				return true
			}
		}
		return false
	}).WithTimeout(25*time.Minute).WithPolling(15*time.Second).Should(BeTrue(), "no finished Workflow for ci/%s@%s (%s)", name, sha, event)
	return phase, digest
}

// ciStatus is Forgejo's combined commit status of ci/<name> at sha
func ciStatus(ctx context.Context, name, sha string) string {
	GinkgoHelper()
	var status struct {
		State string `json:"state"`
	}
	Expect(forgejoAs(ctx, "", "GET", "/repos/ci/"+name+"/commits/"+sha+"/status", nil, &status)).To(Equal(http.StatusOK))
	return status.State
}

// Step 10f: a push to a repository of org ci builds its image with Buildah in a user namespace, pushes it to zot, signs
// it and attests its provenance and SBOM with OpenBao's transit key, and Forgejo shows the result
var _ = Describe("CI", Label("sandbox", "ci"), func() {
	waitForAppBeforeEach("https://" + forgejoHost + "/api/healthz")
	// org ci's bot, its token and the webhook come from lab infra forgejo sync, which production's deploy runs and the
	// sandbox only in specs: run it (it changes nothing when all is in place), then wait for the token in namespace ci
	BeforeEach(func(ctx SpecContext) {
		lab(ctx, "infra", "forgejo", "sync", "--env", labEnv)
		_, err := kube.Kubectl(ctx, "ci", "annotate", "externalsecret", "forgejo", fmt.Sprintf("force-sync=%d", time.Now().UnixNano()), "--overwrite")
		Expect(err).NotTo(HaveOccurred())
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, "ci", "get", "externalsecret", "forgejo", "-o", `jsonpath={.status.conditions[?(@.type=="Ready")].status}`)
			return out
		}).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(Equal("True"), "Secret ci/forgejo has no token")
	}, NodeTimeout(10*time.Minute))

	It("builds, pushes, signs and attests a push to the default branch", func(ctx SpecContext) {
		name := fmt.Sprint("ci-test-", time.Now().Unix())
		sha := ciRepo(ctx, name, map[string]string{"Containerfile": "FROM docker.io/library/busybox:1.37.0\nRUN echo built > /built\n"})
		phase, digest := ciWorkflow(ctx, name, sha)
		Expect(phase).To(Equal("Succeeded"))
		Expect(digest).To(HavePrefix("sha256:"))
		Eventually(ctx, func() string { return ciStatus(ctx, name, sha) }).WithTimeout(2 * time.Minute).WithPolling(5 * time.Second).Should(Equal("success"))

		// Verified with the public key Kyverno uses, without a transparency log (the signing skips it)
		dir := GinkgoT().TempDir()
		public, err := kube.Kubectl(ctx, "ci", "get", "configmap", "ci-signing-public-key", "-o", "jsonpath={.data.cosign\\.pub}")
		Expect(err).NotTo(HaveOccurred(), public)
		Expect(os.WriteFile(filepath.Join(dir, "cosign.pub"), []byte(public), 0o600)).To(Succeed())
		env := []string{"DOCKER_CONFIG=" + dir}
		cosign(ctx, env, generatedValue(ctx, "ci/generated/registry", "password"), "login", registryHost, "-u", "ci", "--password-stdin")
		image := registryHost + "/" + name + "@" + digest
		verify := []string{"--key", filepath.Join(dir, "cosign.pub"), "--insecure-ignore-tlog=true", "--allow-insecure-registry"}
		cosign(ctx, env, "", append([]string{"verify"}, append(verify, image)...)...)
		cosign(ctx, env, "", append([]string{"verify-attestation", "--type", "slsaprovenance1"}, append(verify, image)...)...)
		cosign(ctx, env, "", append([]string{"verify-attestation", "--type", "spdxjson"}, append(verify, image)...)...)

		// The run's volume goes with it. Only this repository's runs count: other specs' pipelines (AppDelivery, Blog, the
		// other CI specs) run beside this one on other Ginkgo processes, each with its own volume (14i). The Sensor passes
		// repo first (platform/ci/templates/sensor.yaml)
		runs, err := kube.Kubectl(ctx, "ci", "get", "workflows.argoproj.io", "-o",
			`jsonpath={range .items[?(@.spec.arguments.parameters[0].value=="ci/`+name+`")]}{.metadata.name}{"\n"}{end}`)
		Expect(err).NotTo(HaveOccurred(), runs)
		Expect(strings.Fields(runs)).NotTo(BeEmpty(), "no run of ci/%s", name)
		Eventually(ctx, func() []string {
			claims, _ := kube.Kubectl(ctx, "ci", "get", "pvc", "-o", "name")
			var left []string
			for _, run := range strings.Fields(runs) {
				if strings.Contains(claims, "persistentvolumeclaim/"+run+"-") {
					left = append(left, run)
				}
			}
			return left
		}).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(BeEmpty(), "the runs' volumes outlive them")
	}, SpecTimeout(35*time.Minute))

	It("refuses a .ci.yaml key it does not know, with a failure status", func(ctx SpecContext) {
		name := fmt.Sprint("ci-bad-", time.Now().Unix())
		sha := ciRepo(ctx, name, map[string]string{"Containerfile": "FROM docker.io/library/busybox:1.37.0\n", ".ci.yaml": "image: site\nprivileged: true\n"})
		phase, digest := ciWorkflow(ctx, name, sha)
		Expect(phase).To(Equal("Failed"))
		Expect(digest).To(BeEmpty())
		Eventually(ctx, func() string { return ciStatus(ctx, name, sha) }).WithTimeout(2 * time.Minute).WithPolling(5 * time.Second).Should(Equal("failure"))
	}, SpecTimeout(30*time.Minute))

	It("builds a pull request without pushing, with a status on its head", func(ctx SpecContext) {
		name := fmt.Sprint("ci-pr-", time.Now().Unix())
		ciRepo(ctx, name, map[string]string{"Containerfile": "FROM docker.io/library/busybox:1.37.0\n"})
		sha := ciCommit(ctx, name, "main", "feature", "change.txt", "a change\n")
		Expect(forgejoAs(ctx, "", "POST", "/repos/ci/"+name+"/pulls", map[string]any{"head": "feature", "base": "main", "title": "a change"}, nil)).
			To(Equal(http.StatusCreated))
		// The API server gives the build's container no Kubernetes token (its pod goes once it passed)
		var mounts string
		Eventually(ctx, func() string {
			mounts, _ = kube.Kubectl(ctx, "ci", "get", "pods", "-l", "homelab/ci-step=build", "-o",
				`jsonpath={range .items[*].spec.containers[?(@.name=="main")].volumeMounts[*]}{.name}={.mountPath}{"\n"}{end}`)
			return mounts
		}).WithTimeout(15 * time.Minute).WithPolling(time.Second).Should(ContainSubstring("no-token=/var/run/secrets/kubernetes.io/serviceaccount"))
		Expect(mounts).NotTo(ContainSubstring("kube-api-access"))
		phase, digest := ciWorkflowFor(ctx, name, sha, "pull_request")
		Expect(phase).To(Equal("Succeeded"))
		Expect(digest).To(BeEmpty(), "a pull request pushed its image")
		Eventually(ctx, func() string { return ciStatus(ctx, name, sha) }).WithTimeout(2 * time.Minute).WithPolling(5 * time.Second).Should(Equal("success"))
	}, SpecTimeout(35*time.Minute))

	It("runs two pushes in a row, each with its own status", func(ctx SpecContext) {
		name := fmt.Sprint("ci-twice-", time.Now().Unix())
		first := ciRepo(ctx, name, map[string]string{"Containerfile": "FROM docker.io/library/busybox:1.37.0\n"})
		second := ciCommit(ctx, name, "main", "", "second.txt", "two\n")
		for _, sha := range []string{first, second} {
			phase, digest := ciWorkflowFor(ctx, name, sha, "push")
			Expect(phase).To(Equal("Succeeded"), sha)
			Expect(digest).To(HavePrefix("sha256:"), sha)
			Eventually(ctx, func() string { return ciStatus(ctx, name, sha) }).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(Equal("success"), sha)
		}
	}, SpecTimeout(45*time.Minute))

	It("keeps a build's cache mounts for the next one, and never a pull request's", func(ctx SpecContext) {
		name := fmt.Sprint("ci-cache-", time.Now().Unix())
		// Each build adds a line to a file it keeps, and fails unless the file holds one line more than there are
		// want-* files in its commit
		first := ciRepo(ctx, name, map[string]string{"Containerfile": "FROM docker.io/library/busybox:1.37.0\nCOPY . /src\n" +
			"RUN --mount=type=cache,id=kept,target=/kept echo run >>/kept/runs; cat /kept/runs; " +
			"[ $(wc -l </kept/runs) -eq $((1 + $(ls /src | grep -c ^want-))) ]; " +
			// A program the build makes in its cache and runs, as Cargo does with every build script
			"mkdir -p /kept/" + name + "; cp /bin/busybox /kept/" + name + "/true; /kept/" + name + "/true\n"})
		phase, _ := ciWorkflowFor(ctx, name, first, "push")
		Expect(phase).To(Equal("Succeeded"), "the first build starts empty")

		change := ciCommit(ctx, name, "main", "feature", "want-pull-request", "")
		Expect(forgejoAs(ctx, "", "POST", "/repos/ci/"+name+"/pulls", map[string]any{"head": "feature", "base": "main", "title": "a change"}, nil)).
			To(Equal(http.StatusCreated))
		phase, _ = ciWorkflowFor(ctx, name, change, "pull_request")
		Expect(phase).To(Equal("Succeeded"), "a pull request starts from the default branch's cache")

		second := ciCommit(ctx, name, "main", "", "want-second", "")
		phase, _ = ciWorkflowFor(ctx, name, second, "push")
		Expect(phase).To(Equal("Succeeded"), "the next push finds the first one's line, and not the pull request's")

		// Falco, when this run deploys it (group security; a release candidate's always does)
		if appDeployed(ctx, "loki") && appDeployed(ctx, "falco") {
			By("Falco does not take a program in the cache for one dropped in the container")
			Consistently(ctx, func(g Gomega) {
				events, err := lokiInstant(ctx, "sum(count_over_time({k8s_namespace_name=\"falco\"} |= `\"k8s.ns.name\":\"ci\"` |= `\"proc.exepath\":\"/kept/"+name+"/true\"` [1h]))")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(events).To(BeEmpty())
			}).WithTimeout(time.Minute).WithPolling(10 * time.Second).Should(Succeed())
		} else {
			AddReportEntry("Falco is not deployed: the cache's programs were not checked (just dev --tests 'ci || falco')", ReportEntryVisibilityAlways)
		}
	}, SpecTimeout(60*time.Minute))

	It("refuses a webhook without org ci's secret", func(ctx SpecContext) {
		// Only a Workflow for this request's commit counts: the other CI specs start theirs in parallel processes
		const sha = "1111111111111111111111111111111111111111"
		started := func() string {
			out, err := kube.Kubectl(ctx, "ci", "get", "workflows.argoproj.io", "-o",
				`jsonpath={range .items[*]}{.metadata.name} {.spec.arguments.parameters[1].value}{"\n"}{end}`)
			Expect(err).NotTo(HaveOccurred(), out)
			var names []string
			for _, line := range strings.Split(out, "\n") {
				if name, value, _ := strings.Cut(line, " "); value == sha {
					names = append(names, name)
				}
			}
			return strings.Join(names, ",")
		}
		Expect(started()).To(BeEmpty())
		// From Forgejo's own pod, the only caller the mesh lets in: a push event with no Authorization header
		body := `{"ref":"refs/heads/main","after":"` + sha + `","repository":{"full_name":"ci/none","default_branch":"main"}}`
		out, _ := kube.Kubectl(ctx, "forgejo", "exec", "deploy/forgejo", "-c", "forgejo", "--", "sh", "-c",
			"wget -q -S -O- --header 'X-Forgejo-Event: push' --header 'Content-Type: application/json' --post-data '"+body+
				"' http://forgejo-eventsource-svc.ci:12000/forgejo 2>&1 || true")
		Expect(out).NotTo(ContainSubstring("200 OK"), "the EventSource accepted a request without the secret")
		Consistently(ctx, started).WithTimeout(30*time.Second).WithPolling(5*time.Second).Should(BeEmpty(), "a Workflow started")
	}, SpecTimeout(5*time.Minute))
})

// Step 10f: the controller runs only Workflows that reference the golden path's templates
var _ = Describe("CIRestrictions", Label("sandbox", "ci"), func() {
	// templates/workflow-policy.yaml: what an editor may submit through Argo Server, which acts as its ServiceAccount
	editor := "system:serviceaccount:argo-workflows:ci-editor"
	submit := func(ctx context.Context, entrypoint, event string) (string, error) {
		spec := map[string]any{"workflowTemplateRef": map[string]any{"name": "pipeline"}, "arguments": map[string]any{"parameters": []map[string]string{
			{"name": "repo", "value": "ci/none"}, {"name": "sha", "value": "1111111111111111111111111111111111111111"},
			{"name": "ref", "value": "refs/heads/main"}, {"name": "event", "value": event}, {"name": "default-branch", "value": "main"}}}}
		if entrypoint != "" {
			spec["entrypoint"] = entrypoint
		}
		doc, _ := json.Marshal(map[string]any{"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow", "metadata": map[string]any{"generateName": "manual-"}, "spec": spec})
		file := filepath.Join(GinkgoT().TempDir(), "workflow.json")
		Expect(os.WriteFile(file, doc, 0o600)).To(Succeed())
		return kube.Kubectl(ctx, "ci", "create", "--dry-run=server", "--as="+editor, "-f", file)
	}

	It("lets only the Sensor start a run that publishes", func(ctx SpecContext) {
		out, err := submit(ctx, "", "push")
		Expect(err).To(HaveOccurred(), out)
		Expect(out).To(ContainSubstring("only the Sensor starts a run with event=push"))
		out, err = submit(ctx, "sign", "pull_request")
		Expect(err).To(HaveOccurred(), out)
		Expect(out).To(ContainSubstring("the golden path's entrypoint"))
		out, err = submit(ctx, "", "pull_request")
		Expect(err).NotTo(HaveOccurred(), "a manual run that does not publish: %s", out)
	}, SpecTimeout(2*time.Minute))

	It("refuses a Workflow with an inline template", func(ctx SpecContext) {
		name := fmt.Sprint("inline-", time.Now().Unix())
		Expect(kube.Apply(ctx, "ci", fmt.Sprintf(`{"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow", "metadata": {"name": %q},
			"spec": {"entrypoint": "main", "templates": [{"name": "main", "container": {"image": "docker.io/library/busybox:1.37.0", "command": ["true"]}}]}}`, name))).To(Succeed())
		DeferCleanup(func(ctx SpecContext) {
			kube.Kubectl(ctx, "ci", "delete", "workflows.argoproj.io", name, "--wait=false")
		}, NodeTimeout(time.Minute))
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, "ci", "get", "workflows.argoproj.io", name, "-o", "jsonpath={.status.phase} {.status.message}")
			return out
		}).WithTimeout(2 * time.Minute).WithPolling(5 * time.Second).Should(And(MatchRegexp(`^(Error|Failed) `), ContainSubstring("workflowTemplateRef")))
		pods, err := kube.Kubectl(ctx, "ci", "get", "pods", "-l", "workflows.argoproj.io/workflow="+name, "-o", "name")
		Expect(err).NotTo(HaveOccurred(), pods)
		Expect(strings.TrimSpace(pods)).To(BeEmpty(), "the inline template ran")

		// Nobody changes a run's arguments afterwards (editors may patch Workflows to stop or retry them)
		out, err := kube.Kubectl(ctx, "ci", "patch", "workflows.argoproj.io", name, "--dry-run=server", "--as="+editor, "--type=merge",
			"-p", `{"spec": {"arguments": {"parameters": [{"name": "event", "value": "push"}]}}}`)
		Expect(err).To(HaveOccurred(), out)
		Expect(out).To(ContainSubstring("do not change after it is created"))
	}, SpecTimeout(5*time.Minute))
})
