package e2e

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Backstage-1 (docs/superpowers/specs/2026-11-16-backstage-design.md): always in the sandbox (decided 2026-11-17)

var backstageHost = "backstage." + suiteDomain

// backstageIdentity signs account in through Kanidm and returns Backstage's token and the identity it issued
// (auth/identity.ts): the OIDC flow sets the refresh cookie, which /refresh trades for a Backstage token
func backstageIdentity(ctx context.Context, account string) (string, string, []string) {
	GinkgoHelper()
	base := "https://" + backstageHost
	start := base + "/api/auth/oidc/start?env=production&scope=" + url.QueryEscape("openid profile email groups")
	cookies := appLogin(ctx, account, ensureCredentials(ctx, account), start, backstageHost)
	var out struct {
		BackstageIdentity struct {
			Token    string `json:"token"`
			Identity struct {
				UserEntityRef       string   `json:"userEntityRef"`
				OwnershipEntityRefs []string `json:"ownershipEntityRefs"`
			} `json:"identity"`
		} `json:"backstageIdentity"`
	}
	Expect(getJSON(ctx, http.MethodGet, base+"/api/auth/oidc/refresh?env=production", cookies, "", "", nil, &out,
		"X-Requested-With", "XMLHttpRequest")).To(Equal(http.StatusOK))
	id := out.BackstageIdentity
	return id.Token, id.Identity.UserEntityRef, id.Identity.OwnershipEntityRefs
}

// backstageAPI calls Backstage's API with a user's token
func backstageAPI(ctx context.Context, token, method, path string, body, out any) int {
	GinkgoHelper()
	status, err := getJSONE(ctx, method, "https://"+backstageHost+path, nil, "", "", body, out, "Authorization", "Bearer "+token)
	Expect(err).NotTo(HaveOccurred())
	return status
}

func backstageReady() {
	BeforeEach(func(ctx SpecContext) {
		waitForApp(ctx, "https://"+backstageHost+"/.backstage/health/v1/readiness")
	}, NodeTimeout(25*time.Minute))
}

// Only homelab-admins and homelab-editors sign in: Kanidm's scopeMap refuses the rest; the identity comes from the
// token's name and groups (no catalog User)
var _ = Describe("BackstageSignIn", Label("sandbox", "backstage", "sso"), func() {
	waitForIdentity()
	backstageReady()
	for _, c := range []struct{ account, group string }{
		{"dev-admin", "homelab-admins"}, {"dev-editor", "homelab-editors"}, {"dev-viewer", ""}, {"dev-outsider", ""},
	} {
		It(c.account, func(ctx SpecContext) {
			if c.group == "" {
				start := "https://" + backstageHost + "/api/auth/oidc/start?env=production"
				Expect(browserDenied(ctx, c.account, ensureCredentials(ctx, c.account), start)).To(ContainSubstring("Access Denied"))
				return
			}
			token, user, owners := backstageIdentity(ctx, c.account)
			Expect(token).NotTo(BeEmpty())
			Expect(user).To(Equal("user:default/" + c.account))
			Expect(owners).To(ConsistOf("user:default/"+c.account, "group:default/"+c.group))
		}, SpecTimeout(15*time.Minute))
	}
})

// The catalog is what lab catalog generate wrote, read from the repository Argo CD syncs; editors may not add to it
var _ = Describe("BackstageCatalog", Label("sandbox", "backstage"), func() {
	waitForIdentity()
	backstageReady()
	It("lists the homelab, owned by its groups", func(ctx SpecContext) {
		token, _, _ := backstageIdentity(ctx, "dev-admin")
		var forgejo struct {
			Metadata struct {
				Links []struct{ URL string } `json:"links"`
			} `json:"metadata"`
			Spec struct{ Owner, System string } `json:"spec"`
		}
		Eventually(ctx, func() int {
			return backstageAPI(ctx, token, http.MethodGet, "/api/catalog/entities/by-name/component/default/forgejo", nil, &forgejo)
		}).WithTimeout(10 * time.Minute).WithPolling(20 * time.Second).Should(Equal(http.StatusOK))
		Expect(forgejo.Spec.Owner).To(Equal("group:default/homelab-admins"))
		Expect(forgejo.Spec.System).To(Equal("homelab-platform"))
		// homelab/host becomes the page's link on the environment's domain (catalog/hostLinks.ts)
		Expect(forgejo.Metadata.Links).To(ContainElement(HaveField("URL", "https://git."+suiteDomain)))
		Expect(backstageAPI(ctx, token, http.MethodGet, "/api/catalog/entities/by-name/group/default/homelab-editors", nil, nil)).
			To(Equal(http.StatusOK))

		editor, _, _ := backstageIdentity(ctx, "dev-editor")
		Expect(backstageAPI(ctx, editor, http.MethodPost, "/api/catalog/locations",
			map[string]string{"type": "url", "target": "https://example.invalid/catalog-info.yaml"}, nil)).To(Equal(http.StatusForbidden))
	}, SpecTimeout(25*time.Minute))
})

// TechDocs builds this repository's MkDocs site from the Domain homelab (catalog-info.yaml's dir:.)
var _ = Describe("BackstageTechDocs", Label("sandbox", "backstage"), func() {
	waitForIdentity()
	backstageReady()
	It("renders the homelab's docs", func(ctx SpecContext) {
		token, _, _ := backstageIdentity(ctx, "dev-editor")
		page := func(path string) string {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet,
				"https://"+backstageHost+"/api/techdocs/static/docs/default/domain/homelab"+path+"index.html", nil)
			if err != nil {
				return ""
			}
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := insecureClient.Do(req)
			if err != nil {
				return ""
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil || resp.StatusCode != http.StatusOK {
				return ""
			}
			return string(body)
		}
		Eventually(ctx, func() bool {
			// The sync builds on first view; the page is served once it is built. Only a trigger: it streams the build
			// and can outlast the client's 30 s on a busy sandbox, which must not fail the spec
			_, _ = getJSONE(ctx, http.MethodGet, "https://"+backstageHost+"/api/techdocs/sync/default/domain/homelab", nil, "", "",
				nil, nil, "Authorization", "Bearer "+token)
			return strings.Contains(page("/"), "<html")
		}).WithTimeout(15*time.Minute).WithPolling(30*time.Second).Should(BeTrue(), "TechDocs never served the homelab's docs")

		// A component's TechDocs tab: the same docs, at the component's page. A sandbox that ran before may hold an older
		// catalog until Backstage reads the location again
		Eventually(ctx, func() string {
			var forgejo struct {
				Metadata struct {
					Annotations map[string]string `json:"annotations"`
				} `json:"metadata"`
			}
			_ = backstageAPI(ctx, token, http.MethodGet, "/api/catalog/entities/by-name/component/default/forgejo", nil, &forgejo)
			return forgejo.Metadata.Annotations["backstage.io/techdocs-entity"] + forgejo.Metadata.Annotations["backstage.io/techdocs-entity-path"]
		}).WithTimeout(10 * time.Minute).WithPolling(15 * time.Second).Should(Equal("domain:default/homelab/tools/forgejo/"))
		Expect(page("/tools/forgejo/")).To(ContainSubstring("<title>Forgejo"), "not Forgejo's page")
	}, SpecTimeout(25*time.Minute))
})

// The template creates a repository in org ci, which the golden path builds, and registers it; an editor may not run
// it. Backstage reads its Forgejo token at start: lab infra forgejo sync writes it, then Backstage restarts on it
var _ = Describe("BackstageTemplate", Label("sandbox", "backstage", "ci"), func() {
	waitForIdentity()
	backstageReady()
	It("creates a repository the golden path builds", func(ctx SpecContext) {
		backstageReadsForgejo(ctx)

		name := fmt.Sprint("bs-test-", time.Now().Unix())
		DeferCleanup(func(ctx SpecContext) { forgejoAs(ctx, "", "DELETE", "/repos/ci/"+name, nil, nil) }, NodeTimeout(time.Minute))
		task := map[string]any{"templateRef": "template:default/ci-repository", "values": map[string]string{"name": name, "description": "Backstage's spec"}}

		editor, _, _ := backstageIdentity(ctx, "dev-editor")
		Expect(backstageAPI(ctx, editor, http.MethodPost, "/api/scaffolder/v2/tasks", task, nil)).To(Equal(http.StatusForbidden))

		admin := backstageCreateRepository(ctx, "ci-repository", name, "Backstage's spec")

		var branch struct {
			Commit struct{ ID string } `json:"commit"`
		}
		Expect(forgejoAs(ctx, "", "GET", "/repos/ci/"+name+"/branches/main", nil, &branch)).To(Equal(http.StatusOK))
		phase, _ := ciWorkflowFor(ctx, name, branch.Commit.ID, "push")
		Expect(phase).To(Equal("Succeeded"))
		Eventually(ctx, func() int {
			return backstageAPI(ctx, admin, http.MethodGet, "/api/catalog/entities/by-name/component/default/"+name, nil, nil)
		}).WithTimeout(5 * time.Minute).WithPolling(15 * time.Second).Should(Equal(http.StatusOK))
	}, SpecTimeout(45*time.Minute))
})

// A component's Kubernetes and Argo CD views read the cluster and Argo CD, read-only
var _ = Describe("BackstagePlugins", Label("sandbox", "backstage"), func() {
	waitForIdentity()
	backstageReady()
	It("shows Backstage's own workloads and Application", func(ctx SpecContext) {
		token, _, _ := backstageIdentity(ctx, "dev-editor")
		var workloads struct {
			Items []struct {
				Resources []struct {
					Type      string           `json:"type"`
					Resources []map[string]any `json:"resources"`
				} `json:"resources"`
			} `json:"items"`
		}
		Eventually(ctx, func() string {
			backstageAPI(ctx, token, http.MethodPost, "/api/kubernetes/resources/workloads/query",
				map[string]any{"auth": map[string]any{}, "entityRef": "component:default/backstage"}, &workloads)
			return fmt.Sprint(workloads)
		}).WithTimeout(5 * time.Minute).WithPolling(20 * time.Second).Should(ContainSubstring("backstage"))

		// /find/name names the Argo CD instance holding the Application; the instance's route returns the Application
		var app struct {
			Status struct {
				Sync struct{ Status string } `json:"sync"`
			} `json:"status"`
		}
		Eventually(ctx, func() int {
			return backstageAPI(ctx, token, http.MethodGet, "/api/argocd/argoInstance/homelab/applications/name/backstage", nil, &app)
		}).WithTimeout(5 * time.Minute).WithPolling(20 * time.Second).Should(Equal(http.StatusOK))
		Expect(app.Status.Sync.Status).To(Equal("Synced"))
	}, SpecTimeout(20*time.Minute))
})

// Backstage's spans reach Tempo: a request through the Gateway with a trace id leaves the backend's span in that trace
var _ = Describe("BackstageTraces", Label("sandbox", "backstage", "traces"), func() {
	backstageReady()
	It("traces a request into the backend", func(ctx SpecContext) {
		password := secretValue(ctx, "grafana", "grafana-admin", "admin-password")
		traceID := randomHex(16)
		traceparent := fmt.Sprintf("00-%s-%s-01", traceID, randomHex(8))
		Eventually(ctx, func() bool {
			if _, err := getJSONE(ctx, http.MethodGet, "https://"+backstageHost+"/.backstage/health/v1/readiness", nil, "", "", nil, nil,
				"traceparent", traceparent); err != nil {
				return false
			}
			var trace map[string]any
			status, err := getJSONE(ctx, http.MethodGet, "https://"+grafanaHost+"/api/datasources/proxy/uid/tempo/api/v2/traces/"+traceID,
				nil, "admin", password, nil, &trace)
			return err == nil && status == http.StatusOK && strings.Contains(fmt.Sprint(trace), "backstage")
		}).WithTimeout(10*time.Minute).WithPolling(20*time.Second).Should(BeTrue(), "no span of Backstage's in trace %s", traceID)
	}, SpecTimeout(20*time.Minute))
})

// After a node restart PostgreSQL may answer later than Backstage starts: Backstage exits on a failed start and comes
// back once the database does (it used to stay up, never retrying)
var _ = Describe("BackstageRecovers", Serial, Label("sandbox", "backstage"), func() {
	backstageReady()
	It("comes back after its database and itself restart together", func(ctx SpecContext) {
		_, err := kube.Kubectl(ctx, "backstage", "delete", "pod", "backstage-db-1", "--wait=false")
		Expect(err).NotTo(HaveOccurred())
		_, err = kube.Kubectl(ctx, "backstage", "delete", "pod", "-l", "app.kubernetes.io/name=backstage", "--wait=false")
		Expect(err).NotTo(HaveOccurred())
		waitForApp(ctx, "https://"+backstageHost+"/.backstage/health/v1/readiness")
	}, SpecTimeout(20*time.Minute))

	// A restart that cut a migration leaves its lock taken, and Backstage then refused to start for good (the release
	// sandbox of 2026-12-06: MigrationLocked, CrashLoopBackOff): its initContainer releases a stale lock first
	It("starts with a migration lock left taken", func(ctx SpecContext) {
		out, err := kube.Kubectl(ctx, "backstage", "exec", "backstage-db-1", "-c", "postgres", "--", "psql", "-d", "backstage",
			"-v", "ON_ERROR_STOP=1", "-c", "UPDATE catalog.knex_migrations_lock SET is_locked = 1")
		Expect(err).NotTo(HaveOccurred(), out)
		_, err = kube.Kubectl(ctx, "backstage", "delete", "pod", "-l", "app.kubernetes.io/name=backstage", "--wait=false")
		Expect(err).NotTo(HaveOccurred())
		waitForApp(ctx, "https://"+backstageHost+"/.backstage/health/v1/readiness")
	}, SpecTimeout(20*time.Minute))
})

// backstageCreateRepository runs a template (ci-repository, hugo-site) as dev-admin, creating ci/<name>, and waits for the task to
// complete; it returns dev-admin's Backstage token. Backstage must hold lab infra forgejo sync's token (BackstageTemplate)
func backstageCreateRepository(ctx context.Context, template, name, description string) string {
	GinkgoHelper()
	task := map[string]any{"templateRef": "template:default/" + template, "values": map[string]string{"name": name, "description": description}}
	admin, _, _ := backstageIdentity(ctx, "dev-admin")
	var created struct{ ID string }
	Eventually(ctx, func() int {
		return backstageAPI(ctx, admin, http.MethodPost, "/api/scaffolder/v2/tasks", task, &created)
	}).WithTimeout(5*time.Minute).WithPolling(20*time.Second).Should(Equal(http.StatusCreated), "the template is not in the catalog yet")
	var status struct{ Status string }
	Eventually(ctx, func() string {
		backstageAPI(ctx, admin, http.MethodGet, "/api/scaffolder/v2/tasks/"+created.ID, nil, &status)
		return status.Status
	}).WithTimeout(5 * time.Minute).WithPolling(10 * time.Second).Should(BeElementOf("completed", "failed", "cancelled"))
	// A task that ended any other way says why only in its events (its steps' log), kept in Backstage's database:
	// the pod's own log is gone once a later spec restarts it
	Expect(status.Status).To(Equal("completed"), "template %s's task %s ended %s; its log:\n%s", template, created.ID, status.Status,
		backstageTaskLog(ctx, admin, created.ID))
	return admin
}

// backstageTaskLog is a scaffolder task's log: each event's step and message, in order
func backstageTaskLog(ctx context.Context, token, id string) string {
	GinkgoHelper()
	var events []struct {
		Type string `json:"type"`
		Body struct {
			StepID  string `json:"stepId"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"body"`
	}
	backstageAPI(ctx, token, http.MethodGet, "/api/scaffolder/v2/tasks/"+id+"/events", nil, &events)
	var log strings.Builder
	for _, e := range events {
		fmt.Fprintf(&log, "%s %s %s %s\n", e.Type, e.Body.StepID, e.Body.Status, e.Body.Message)
	}
	return log.String()
}

// backstageReadsForgejo gives Backstage lab infra forgejo sync's token (Backstage reads it only at start)
func backstageReadsForgejo(ctx context.Context) {
	GinkgoHelper()
	lab(ctx, "infra", "forgejo", "sync", "--env", labEnv)
	// The Secret may already exist with an older token: wait for ESO's refresh after the request, not for the Secret
	requested := time.Now().Truncate(time.Second)
	_, err := kube.Kubectl(ctx, "backstage", "annotate", "externalsecret", "backstage-forgejo", "force-sync="+fmt.Sprint(requested.Unix()), "--overwrite")
	Expect(err).NotTo(HaveOccurred())
	Eventually(ctx, func() bool {
		out, _ := kube.Kubectl(ctx, "backstage", "get", "externalsecret", "backstage-forgejo", "-o", "jsonpath={.status.refreshTime}")
		refreshed, err := time.Parse(time.RFC3339, strings.TrimSpace(out))
		return err == nil && !refreshed.Before(requested)
	}).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "ESO did not refresh backstage-forgejo")
	// Backstage reads the token only at its start, so it restarts only when the Secret's data changed since its pods
	// started: each pod carries the data hash it started with (14i: a restart in every call restarted Backstage under
	// the other specs, and a request right after it reached the old pod as it terminated: 503)
	hash := func() string {
		out, err := kube.Kubectl(ctx, "backstage", "get", "secret", "backstage-forgejo", "-o", `jsonpath={.metadata.annotations.reconcile\.external-secrets\.io/data-hash}`)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).NotTo(BeEmpty(), "backstage-forgejo has no data hash")
		return out
	}
	want := hash()
	pods, err := kube.Kubectl(ctx, "backstage", "get", "pods", "-l", "app.kubernetes.io/name=backstage", "-o",
		`jsonpath={range .items[*]}{.metadata.annotations.homelab-test/forgejo-data-hash}{"\n"}{end}`)
	Expect(err).NotTo(HaveOccurred())
	if strings.TrimSpace(pods) == want {
		return
	}
	_, err = kube.Kubectl(ctx, "backstage", "rollout", "restart", "deployment/backstage")
	Expect(err).NotTo(HaveOccurred())
	_, err = kube.Kubectl(ctx, "backstage", "rollout", "status", "deployment/backstage", "--timeout=10m")
	Expect(err).NotTo(HaveOccurred())
	// The old pod is gone, not only terminating, before anything calls Backstage
	Eventually(ctx, func() string {
		out, _ := kube.Kubectl(ctx, "backstage", "get", "pods", "-l", "app.kubernetes.io/name=backstage", "-o",
			`jsonpath={range .items[*]}{.metadata.name}{" "}{.metadata.deletionTimestamp}{"\n"}{end}`)
		return strings.TrimSpace(out)
	}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(MatchRegexp(`^\S+$`), "Backstage's old pod did not go")
	name, err := kube.Kubectl(ctx, "backstage", "get", "pods", "-l", "app.kubernetes.io/name=backstage", "-o", "jsonpath={.items[0].metadata.name}")
	Expect(err).NotTo(HaveOccurred())
	_, err = kube.Kubectl(ctx, "backstage", "annotate", "pod", strings.TrimSpace(name), "homelab-test/forgejo-data-hash="+want, "--overwrite")
	Expect(err).NotTo(HaveOccurred())
	waitForApp(ctx, "https://"+backstageHost+"/.backstage/health/v1/readiness")
}

// backstageUnregister removes the catalog location of ci/<name>'s catalog-info.yaml, which template ci-repository
// registers: a repository created again under the same name is otherwise refused (409) at its catalog:register step
func backstageUnregister(ctx context.Context, token, name string) {
	GinkgoHelper()
	var locations []struct {
		Data struct {
			ID     string `json:"id"`
			Target string `json:"target"`
		} `json:"data"`
	}
	Expect(backstageAPI(ctx, token, http.MethodGet, "/api/catalog/locations", nil, &locations)).To(Equal(http.StatusOK))
	for _, l := range locations {
		if strings.Contains(l.Data.Target, "/ci/"+name+"/") {
			Expect(backstageAPI(ctx, token, http.MethodDelete, "/api/catalog/locations/"+l.Data.ID, nil, nil)).To(BeElementOf(http.StatusNoContent, http.StatusOK))
		}
	}
}
