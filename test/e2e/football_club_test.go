package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	footballApp      = "football-club"
	footballDatabase = footballApp + "-db"
	footballInstance = footballDatabase + "-1"
	// apps/football-club.yaml's database image: psql and pg_isready, already on the node
	footballPostgres = "ghcr.io/cloudnative-pg/postgresql:18.7-standard-trixie"
)

// footballSQL runs one statement in the site's database, inside its pod, and returns what it printed
func footballSQL(ctx context.Context, sql string) (string, error) {
	out, err := kube.Kubectl(ctx, footballApp, "exec", footballInstance, "-c", "postgres", "--",
		"psql", "-d", footballApp, "-v", "ON_ERROR_STOP=1", "-qtAc", sql)
	return strings.TrimSpace(out), err
}

// footballPod runs a restricted pod of the database's image in a namespace until it ends, and returns its phase and
// its log
func footballPod(ctx context.Context, namespace, name, script string, env []map[string]any) (phase, logs string) {
	GinkgoHelper()
	container := map[string]any{"name": name, "image": footballPostgres, "command": []string{"bash", "-c", script}, "env": env,
		"securityContext": restrictedContainerSecurity}
	manifest, err := json.Marshal(map[string]any{
		"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": name},
		"spec": map[string]any{"restartPolicy": "Never", "securityContext": restrictedPodSecurity, "containers": []any{container}},
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(kube.Apply(ctx, namespace, string(manifest))).To(Succeed())
	DeferCleanup(func(ctx SpecContext) {
		_, _ = kube.Kubectl(ctx, namespace, "delete", "pod", name, "--ignore-not-found", "--wait=false")
	}, NodeTimeout(time.Minute))
	Eventually(ctx, func() string {
		phase, _ = kube.Kubectl(ctx, namespace, "get", "pod", name, "-o", "jsonpath={.status.phase}")
		return phase
	}).WithTimeout(3*time.Minute).WithPolling(3*time.Second).Should(Or(Equal("Succeeded"), Equal("Failed")), "pod %s/%s did not end", namespace, name)
	logs, _ = kube.Kubectl(ctx, namespace, "logs", name)
	return phase, logs
}

// footballPods are the UIDs of the site's running pods, the database's left out
func footballPods(ctx context.Context) []string {
	GinkgoHelper()
	out, err := kube.Kubectl(ctx, footballApp, "get", "pods", "-l", "app.kubernetes.io/instance="+footballApp+",rollouts-pod-template-hash",
		"-o", `jsonpath={range .items[?(@.status.phase=="Running")]}{.metadata.uid}{" "}{.metadata.deletionTimestamp}{"\n"}{end}`)
	Expect(err).NotTo(HaveOccurred(), out)
	var uids []string
	for _, line := range strings.Split(out, "\n") {
		// A uid alone: a pod on its way out also names when
		if fields := strings.Fields(line); len(fields) == 1 {
			uids = append(uids, fields[0])
		}
	}
	return uids
}

// The football club's site (docs/superpowers/specs/2026-12-29-football-club-design.md). The sandbox never has its
// private image, so it runs the placeholder; its database, who reaches it and its backup are production's
var _ = Describe("FootballClub", Label("sandbox", "football"), Ordered, ContinueOnFailure, func() {
	It("serves its placeholder on its host", func(ctx SpecContext) {
		Eventually(ctx, func() string {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+footballApp+"."+suiteDomain+"/", nil)
			if err != nil {
				return err.Error()
			}
			resp, err := insecureClient.Do(req)
			if err != nil {
				return err.Error()
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			return fmt.Sprint(resp.StatusCode, " ", string(body))
		}).WithTimeout(10 * time.Minute).WithPolling(10 * time.Second).Should(And(HavePrefix("200 "), ContainSubstring("homelab-coming-soon")))
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, "argocd", "get", "applications.argoproj.io", footballApp, "-o", "jsonpath={.status.sync.status} {.status.health.status}")
			return out
		}).WithTimeout(10 * time.Minute).WithPolling(10 * time.Second).Should(Equal("Synced Healthy"))
	}, SpecTimeout(21*time.Minute))

	It("opens its database to its own namespace only", func(ctx SpecContext) {
		// DATABASE_URL as the site gets it
		uri := []map[string]any{{"name": "DATABASE_URL", "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": footballDatabase + "-app", "key": "uri"}}}}
		suffix := fmt.Sprint(time.Now().Unix())
		phase, logs := footballPod(ctx, footballApp, "psql-"+suffix, `psql "$DATABASE_URL" -tAc "select current_database()"`, uri)
		Expect(phase).To(Equal("Succeeded"), logs)
		Expect(strings.TrimSpace(logs)).To(Equal(footballApp))

		ready := "pg_isready -t 5 -h " + footballDatabase + "-rw." + footballApp + ".svc.cluster.local"
		phase, logs = footballPod(ctx, footballApp, "ready-"+suffix, ready, nil)
		Expect(phase).To(Equal("Succeeded"), logs)
		// The same question from the mesh's other side
		other := "football-other-" + suffix
		Expect(kube.Apply(ctx, "", fmt.Sprintf(`{"apiVersion":"v1","kind":"Namespace","metadata":{"name":%q,"labels":{"istio.io/dataplane-mode":"ambient"}}}`, other))).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { _ = kube.DeleteNamespace(ctx, other) }, NodeTimeout(5*time.Minute))
		phase, logs = footballPod(ctx, other, "ready", ready, nil)
		Expect(phase).To(Equal("Failed"), logs)
		Expect(logs).To(ContainSubstring("no response"))
	}, SpecTimeout(12*time.Minute))

	It("comes back from its local snapshot", func(ctx SpecContext) {
		_, err := footballSQL(ctx, "create table if not exists restore_probe (v text); truncate restore_probe; insert into restore_probe values ('before')")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func(ctx SpecContext) { _, _ = footballSQL(ctx, "drop table if exists restore_probe") }, NodeTimeout(time.Minute))

		// One snapshot per claim and hour: this hour's, taken before the row, would be what is restored
		_, _ = kube.Kubectl(ctx, footballApp, "delete", "volumesnapshots.snapshot.storage.k8s.io",
			footballInstance+"-"+time.Now().UTC().Format("2006010215"), "--ignore-not-found")
		started := time.Now().Truncate(time.Second)
		runCronJob(ctx, "velero", "snapshots")
		Eventually(ctx, func() bool {
			out, _ := kube.Kubectl(ctx, footballApp, "get", "volumesnapshots.snapshot.storage.k8s.io",
				"-l", "homelab/snapshot=hourly,homelab/pvc="+footballInstance, "-o",
				`jsonpath={range .items[*]}{.metadata.creationTimestamp} {.status.readyToUse}{"\n"}{end}`)
			for _, line := range strings.Split(out, "\n") {
				created, ready, _ := strings.Cut(line, " ")
				at, err := time.Parse(time.RFC3339, created)
				if err == nil && !at.Before(started) && ready == "true" {
					return true
				}
			}
			return false
		}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "no ready snapshot of the database from this run")
		snapshotted := time.Now()

		_, err = footballSQL(ctx, "update restore_probe set v = 'after'")
		Expect(err).NotTo(HaveOccurred())
		pods := footballPods(ctx)
		Expect(pods).To(HaveLen(2))
		lab(ctx, "backup", "restore", footballApp, "--at", snapshotted.Format(time.RFC3339), "--wait", "10m", "--yes", "--env", labEnv)
		Eventually(ctx, func() string {
			out, err := footballSQL(ctx, "select v from restore_probe")
			if err != nil {
				return err.Error()
			}
			return out
		}).WithTimeout(5 * time.Minute).WithPolling(5 * time.Second).Should(Equal("before"))
		// The site's pods are new: they migrate a restored database only when they start
		after := footballPods(ctx)
		Expect(after).To(HaveLen(2))
		for _, uid := range after {
			Expect(pods).NotTo(ContainElement(uid), "a pod of the site from before the restore still runs")
		}
	}, SpecTimeout(25*time.Minute))
})
