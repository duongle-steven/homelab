package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/argocd"
	"github.com/duongle-steven/homelab/test/internal/identity"
	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// TestE2E runs the cluster specs: just test e2e --env <env> chooses them by label (test/scopes.yaml's labels:)
func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "e2e")
}

// A spec whose labels need a sandbox group the run did not deploy is skipped, or fails when the run asked for it
// (test/scopes.yaml deployGroups; just dev deploys what its selection needs, so this only meets a hand-run filter)
var _ = BeforeEach(func(ctx SpecContext) {
	skipUnlessGroups(ctx, scopeMap().GroupsOfLabels(CurrentSpecReport().Labels()))
})

// Ginkgo runs the top-level containers in a random order (its seed is in the report), where go test ran the files in
// order and the first specs' long waits let a fresh sandbox or testbed finish its first sync before the shorter ones. So
// every local run first waits, at most 20 minutes, for Argo CD's Applications to settle; then the specs run as they
// are, each failing on its own (a Degraded app fails its specs, not the suite). Production is never waited on
//
// With --procs (just test e2e, 14i) process 1 alone does this, and the others wait for it: it also enrols the test
// accounts' passkeys once, in the sandbox, so two processes never enrol the same account at once (each enrolment
// replaces the account's credential and rewrites the shared Secret identity-test-credentials)
var _ = SynchronizedBeforeSuite(func(ctx SpecContext) []byte {
	settle(ctx)
	waitForClients(ctx)
	enrolTestAccounts(ctx)
	freshBackstage(ctx)
	return nil
}, func(SpecContext, []byte) {}, NodeTimeout(45*time.Minute))

// waitForClients waits, at most 10 minutes, until kaniop has finished every OAuth2 client, its scope map included: Argo CD
// reports the apps Healthy before that, and their first sign-ins would be refused. Past the limit the specs run anyway,
// each failing on its own
func waitForClients(ctx SpecContext) {
	if suiteEnv() != "dev" {
		return
	}
	deadline := time.Now().Add(10 * time.Minute)
	for {
		out, err := kube.Kubectl(ctx, "", "get", "kanidmoauth2clients.kaniop.rs", "--all-namespaces", "-o", "json")
		var pending []string
		if err == nil {
			pending, err = identity.PendingClients([]byte(out))
		}
		if err == nil && len(pending) == 0 {
			return
		}
		if err != nil {
			pending = []string{err.Error()}
		}
		if time.Now().After(deadline) {
			GinkgoWriter.Printf("Kanidm's clients are not all ready after 10 minutes, running the specs anyway: %s\n", strings.Join(pending, ", "))
			return
		}
		sleep(ctx, 5*time.Second)
		Expect(ctx.Err()).NotTo(HaveOccurred())
	}
}

// enrolTestAccounts enrols every test account in a parallel sandbox run once Kanidm's smoke client exists (one process
// needs no head start). A failure here fails no spec: each identity spec enrols its account itself if it is still
// missing, as before 14i
func enrolTestAccounts(ctx SpecContext) {
	if suite, _ := GinkgoConfiguration(); suiteEnv() != "dev" || suite.ParallelTotal == 1 {
		return
	}
	if _, err := kube.Kubectl(ctx, "kanidm", "get", "secret", "smoke-kanidm-oauth2-credentials", "-o", "name"); err != nil {
		GinkgoWriter.Printf("Kanidm's smoke client is not there yet, the identity specs enrol their accounts themselves: %v\n", err)
		return
	}
	for _, account := range testAccounts {
		// The first failed assertion stops the enrolment (InterceptGomegaFailures would run on, storing a passkey
		// Kanidm never accepted)
		if err := InterceptGomegaFailure(func() { ensureCredentials(ctx, account.name) }); err != nil {
			GinkgoWriter.Printf("enrolling %s failed, its specs enrol it themselves: %v\n", account.name, err)
		}
	}
}

// freshBackstage restarts Backstage once, before any spec, if it runs with an older Forgejo token than its Secret holds,
// so the specs that create repositories through it (AppDelivery, BackstageTemplate, Blog) find it current and restart
// it under no other spec. A failure here fails no spec: each restarts it itself if still needed
func freshBackstage(ctx SpecContext) {
	if suiteEnv() != "dev" {
		return
	}
	if _, err := kube.Kubectl(ctx, "backstage", "get", "deployment", "backstage", "-o", "name"); err != nil {
		return
	}
	if err := InterceptGomegaFailure(func() { backstageReadsForgejo(ctx) }); err != nil {
		GinkgoWriter.Printf("Backstage's token check failed, its specs check it themselves: %v\n", err)
	}
}

// settle runs Forgejo's sync and waits for Argo CD and the mesh, in the sandbox and on the testbed only
func settle(ctx SpecContext) {
	if _, local := map[string]bool{"dev": true, "testbed": true}[suiteEnv()]; !local {
		return
	}
	syncForgejo(ctx)
	deadline := time.Now().Add(20 * time.Minute)
	var waiting []string
	for {
		out, err := kube.Kubectl(ctx, "argocd", "get", "applications.argoproj.io", "-o", "json")
		if err == nil {
			waiting, err = argocd.Unsynced([]byte(out))
		}
		if err == nil && len(waiting) == 0 {
			waitForMesh(ctx)
			return
		}
		if err != nil {
			waiting = []string{err.Error()}
		}
		if time.Now().After(deadline) {
			GinkgoWriter.Printf("Argo CD has not settled after 20 minutes, running the specs anyway: %s\n", strings.Join(waiting, ", "))
			return
		}
		sleep(ctx, 15*time.Second)
		Expect(ctx.Err()).NotTo(HaveOccurred())
	}
}

// waitForMesh waits, at most 20 minutes, until every ztunnel is Ready and every pod has its sandbox: after a sandbox
// restart Argo CD reports Healthy while the mesh is still deadlocked (the watchdog clears it in 5 to 14 minutes), and
// the specs through the mesh would fail meanwhile (the 14f-2 review). Past the limit the specs run anyway
func waitForMesh(ctx SpecContext) {
	deadline := time.Now().Add(20 * time.Minute)
	for {
		ztunnel, err1 := kube.Kubectl(ctx, "istio-system", "get", "pods", "-l", "app=ztunnel", "-o",
			`jsonpath={range .items[*]}{.status.containerStatuses[0].ready}{" "}{end}`)
		pending, err2 := kube.Kubectl(ctx, "", "get", "pods", "--all-namespaces", "--field-selector", "status.phase=Pending", "-o",
			`jsonpath={range .items[*]}{.metadata.namespace}/{.metadata.name} {.status.conditions[?(@.type=="PodReadyToStartContainers")].status}{"\n"}{end}`)
		var sandboxless []string
		for _, line := range strings.Split(pending, "\n") {
			if f := strings.Fields(line); len(f) == 2 && f[1] == "False" {
				sandboxless = append(sandboxless, f[0])
			}
		}
		if err1 == nil && err2 == nil && ztunnel != "" && !strings.Contains(ztunnel, "false") && len(sandboxless) == 0 {
			return
		}
		if time.Now().After(deadline) {
			GinkgoWriter.Printf("the mesh has not settled after 20 minutes, running the specs anyway: ztunnel ready %q, pods without a sandbox %v\n", ztunnel, sandboxless)
			return
		}
		sleep(ctx, 15*time.Second)
		Expect(ctx.Err()).NotTo(HaveOccurred())
	}
}

// refreshExternalSecrets makes every ExternalSecret read OpenBao again now and waits until each has: a group deployed
// again (git, after just dev removed it) gets a new Forgejo whose users' tokens sync has just written, while the Secrets
// of ci, Kargo and Backstage still held the old Forgejo's until their next refresh, and the first builds failed on 401
// (2026-12-02)
func refreshExternalSecrets(ctx SpecContext) {
	stamp := time.Now().UTC()
	_, err := kube.Kubectl(ctx, "", "annotate", "externalsecrets", "--all-namespaces", "--all", fmt.Sprintf("force-sync=%d", stamp.UnixNano()), "--overwrite")
	Expect(err).NotTo(HaveOccurred())
	Eventually(ctx, func() []string {
		out, err := kube.Kubectl(ctx, "", "get", "externalsecrets", "--all-namespaces", "-o",
			`jsonpath={range .items[*]}{.metadata.namespace}/{.metadata.name} {.status.conditions[?(@.type=="Ready")].status} {.status.refreshTime}{"\n"}{end}`)
		if err != nil {
			return []string{err.Error()}
		}
		var stale []string
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			f := strings.Fields(line)
			// One that cannot read its key (Telegram's until a person writes the bot) is left to its own specs
			if len(f) < 3 || f[1] != "True" {
				continue
			}
			// refreshTime has a precision of seconds
			if t, err := time.Parse(time.RFC3339, f[2]); err != nil || t.Before(stamp.Truncate(time.Second)) {
				stale = append(stale, f[0])
			}
		}
		return stale
	}).WithTimeout(3*time.Minute).WithPolling(5*time.Second).Should(BeEmpty(), "ExternalSecrets not read again after lab infra forgejo sync")
}

// syncForgejo runs lab infra forgejo sync once Forgejo answers, at most 15 minutes, as production's deploy does
// before Argo CD reads Forgejo: our apps' versions come from ops/releases (docs/how-to/operate/app-delivery.md), which
// Applications read from their first sync. A Forgejo that never answers leaves its specs to fail on their own
func syncForgejo(ctx SpecContext) {
	// Forgejo is group git's: a run without it has nothing to sync (waiting cost every such run 15 minutes)
	if suiteEnv() != "dev" || !appDeployed(ctx, "forgejo") {
		return
	}
	deadline := time.Now().Add(15 * time.Minute)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+forgejoHost+"/api/healthz", nil)
		Expect(err).NotTo(HaveOccurred())
		if resp, err := insecureClient.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				// A Forgejo that answers can still lose its database for a moment while the node starts everything
				// (#312's sandbox: one 500 failed the whole suite). sync is safe to run again
				err := InterceptGomegaFailure(func() { lab(ctx, "infra", "forgejo", "sync", "--env", labEnv) })
				if err == nil {
					refreshExternalSecrets(ctx)
					return
				}
				GinkgoWriter.Printf("lab infra forgejo sync failed, trying again: %v\n", err)
				Expect(time.Now().Before(deadline)).To(BeTrue(), "lab infra forgejo sync kept failing: %v", err)
			}
		}
		if time.Now().After(deadline) {
			GinkgoWriter.Printf("Forgejo has not answered after 15 minutes: no lab infra forgejo sync before the specs\n")
			return
		}
		sleep(ctx, 15*time.Second)
		Expect(ctx.Err()).NotTo(HaveOccurred())
	}
}
