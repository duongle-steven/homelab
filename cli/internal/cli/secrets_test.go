package cli

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/cli/internal/backup"
	"github.com/duongle-steven/homelab/cli/internal/rotate"
	"github.com/duongle-steven/homelab/cli/internal/workload"
	"github.com/spf13/cobra"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"
)

type countingMethod struct{ calls *int }

func (m countingMethod) Prepare(context.Context, rotate.Entry) error { *m.calls++; return nil }
func (m countingMethod) Switch(context.Context, rotate.Entry) error  { *m.calls++; return nil }
func (m countingMethod) Verify(context.Context, rotate.Entry) error  { *m.calls++; return nil }
func (m countingMethod) Revoke(context.Context, rotate.Entry) error  { *m.calls++; return nil }

type memoryRecords map[string]rotate.Record

func (m memoryRecords) Get(_ context.Context, e rotate.Entry) (rotate.Record, error) {
	return m[e.Name], nil
}
func (m memoryRecords) Set(_ context.Context, e rotate.Entry, r rotate.Record) error {
	m[e.Name] = r
	return nil
}

// fakeRotation replaces newRotation: app passwords and generated secrets use a counting method, every workload has
// one replica
func fakeRotation(t *testing.T, records memoryRecords) *int {
	t.Helper()
	calls := new(int)
	previous := newRotation
	newRotation = func(_ *cobra.Command, entries []rotate.Entry) (*rotation, error) {
		return &rotation{
			Rotator: &rotate.Rotator{
				Entries: entries,
				Methods: map[rotate.Kind]rotate.Method{rotate.KindAppPassword: countingMethod{calls}, rotate.KindGenerated: countingMethod{calls}},
				Store:   records,
				Backups: func(context.Context) ([]backup.Run, error) {
					return []backup.Run{{Name: "daily-1", Schedule: "daily", Phase: "Completed", Started: time.Now().Add(-time.Hour)}}, nil
				},
				Idle: func(context.Context, string) (bool, error) { return true, nil },
				Out:  io.Discard,
				Poll: time.Millisecond, Wait: time.Second,
				Lock: &rotate.LeaseLocker{Kube: fake.NewClientset(), Namespace: "secrets-rotation"},
			},
			Replicas: func(context.Context, string, workload.Ref) (int32, error) { return 1, nil },
		}, nil
	}
	t.Cleanup(func() { newRotation = previous })
	return calls
}

func TestSecretsRotateUnknownNameBeforeCluster(t *testing.T) {
	previous := newRotation
	newRotation = func(*cobra.Command, []rotate.Entry) (*rotation, error) {
		t.Fatal("a mistyped name reached the cluster")
		return nil, nil
	}
	t.Cleanup(func() { newRotation = previous })
	_, err := runLab(t, "", false, "secrets", "rotate", "grafana.admn")
	if err == nil || !strings.Contains(err.Error(), "grafana.admin") {
		t.Fatalf("error = %v", err)
	}
	if _, err := runLab(t, "", false, "secrets", "rotate", "--all", "--skip-backup-check="); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("an empty reason: error = %v", err)
	}
}

func TestSecretsRotateAsksFirst(t *testing.T) {
	calls := fakeRotation(t, memoryRecords{})
	out, err := runLab(t, "", false, "secrets", "rotate", "grafana.admin")
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(out, "changes it in grafana first, then in OpenBao; no restart") || strings.Contains(out, "restarts") {
		t.Fatalf("plan = %q", out)
	}
	out, _ = runLab(t, "", false, "secrets", "rotate", "ntfy.alerts-password")
	if !strings.Contains(out, "restarts Deployment ntfy/ntfy (one replica: it stops briefly)") {
		t.Fatalf("plan = %q", out)
	}
	if *calls != 0 {
		t.Fatalf("%d method calls without confirmation", *calls)
	}
	out, err = runLab(t, "y\n", true, "secrets", "rotate", "grafana.admin")
	if err != nil || *calls != 4 || !strings.Contains(out, "grafana.admin: rotated") {
		t.Fatalf("after yes: %v, %d calls, %q", err, *calls, out)
	}
}

func TestSecretsRotateScheduledDoesNotAsk(t *testing.T) {
	records := memoryRecords{}
	fakeRotation(t, records)
	entries, err := rotate.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		records[e.Name] = rotate.Record{Phase: rotate.PhaseDone, At: time.Now()}
	}
	out, err := runLab(t, "", false, "secrets", "rotate", "--scheduled")
	if err != nil || !strings.Contains(out, "Nothing is due.") {
		t.Fatalf("nothing due: %v, %q", err, out)
	}
	records["ntfy.alerts-token"] = rotate.Record{Phase: rotate.PhaseDone, At: time.Now().Add(-120 * 24 * time.Hour)}
	out, err = runLab(t, "", false, "secrets", "rotate", "--scheduled")
	if err == nil || strings.Contains(err.Error(), "--yes") || !strings.Contains(err.Error(), "overdue") {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(out, "ntfy.alerts-token: skipped: no method yet for kind ntfy-overlap (overdue)") {
		t.Fatalf("out = %q", out)
	}
}

func TestSecretsRotateScriptAnswersWithSteps(t *testing.T) {
	fakeRotation(t, memoryRecords{})
	out, err := runLab(t, "", false, "secrets", "rotate", "state.passphrase", "--yes")
	if err != nil || !strings.Contains(out, "scripts/rotate-state-passphrase") {
		t.Fatalf("script: %v, %q", err, out)
	}
	if _, err := runLab(t, "", false, "secrets", "rotate", "openbao.unseal-key", "--yes"); err == nil {
		t.Fatal("a never entry named alone exited 0")
	}
}

func TestSecretsList(t *testing.T) {
	at := time.Date(2026, 9, 1, 3, 0, 0, 0, time.Local)
	fakeRotation(t, memoryRecords{
		"ntfy.alerts-token": {Phase: rotate.PhaseDone, At: at, By: "rotation-job"},
		"grafana.admin":     {Phase: rotate.PhaseSwitched},
	})
	out, err := runLab(t, "", false, "secrets", "list")
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if name, _, ok := strings.Cut(line, " "); ok {
			lines[name] = line
		}
	}
	for name, want := range map[string][]string{
		"ntfy.alerts-token":     {"ntfy-overlap", "90d", "2026-09-01 03:00:00 by rotation-job", "2026-11-30"},
		"grafana.admin":         {"app-password", "command", "never (interrupted after switched"},
		"openbao.unseal-key":    {"never", "-"},
		"registry.ci":           {"90d", "now"},
		"kanidm-client.grafana": {"kaniop-client", "2"},
	} {
		for _, w := range want {
			if !strings.Contains(lines[name], w) {
				t.Errorf("%s: %q lacks %q", name, lines[name], w)
			}
		}
	}
}

// just infra deploy production warns about the workstation entries that are due, one line each with the command
func TestSecretsListDueWorkstation(t *testing.T) {
	recent := time.Now().Add(-24 * time.Hour)
	fakeRotation(t, memoryRecords{
		"cloudflare.cert-manager": {Phase: rotate.PhaseDone, At: time.Now().Add(-100 * 24 * time.Hour), By: "steven"},
		"cloudflare.external-dns": {Phase: rotate.PhaseDone, At: recent, By: "steven"},
		"backup.r2-token":         {Phase: rotate.PhaseDone, At: recent, By: "steven"},
		"forgejo.deploy-token":    {Phase: rotate.PhaseDone, At: time.Now().Add(-95 * 24 * time.Hour), By: "steven"},
		"forgejo.ci-bot-token":    {Phase: rotate.PhaseDone, At: time.Now().Add(-1 * 24 * time.Hour), By: "steven"},
		"forgejo.argocd-token":    {Phase: rotate.PhaseDone, At: recent, By: "steven"},
		"forgejo.backstage-token": {Phase: rotate.PhaseDone, At: recent, By: "steven"},
		"forgejo.kargo-token":     {Phase: rotate.PhaseDone, At: recent, By: "steven"},
		"forgejo.renovate-token":  {Phase: rotate.PhaseDone, At: recent, By: "steven"},
		"ntfy.alerts-token":       {Phase: rotate.PhaseDone, At: time.Now().Add(-200 * 24 * time.Hour), By: "rotation-job"},
	})
	out, err := runLab(t, "", false, "secrets", "list", "--due", "--workstation")
	if err != nil {
		t.Fatal(err)
	}
	// OpenTofu's and Forgejo's tokens (workstation entries), never the CronJob's (ntfy's token is overdue but not listed).
	// The B2 mirror's two OpenTofu tokens (threat model G9) have no rotation record here, so they list as never rotated.
	want := "due: forgejo.deploy-token (since " + time.Now().Add(-5*24*time.Hour).Local().Format(time.DateOnly) + "): lab secrets rotate forgejo.deploy-token\n" +
		"due: cloudflare.cert-manager (since " + time.Now().Add(-10*24*time.Hour).Local().Format(time.DateOnly) + "): lab secrets rotate cloudflare.cert-manager\n" +
		"due: backup-mirror.b2-key (never rotated): lab secrets rotate backup-mirror.b2-key\n" +
		"due: backup-mirror.r2-read (never rotated): lab secrets rotate backup-mirror.r2-read\n"
	if out != want {
		t.Fatalf("out = %q, want %q", out, want)
	}
}

// The golden path is idle when no Workflow in ci is pending or running: between two steps a running Workflow has no
// pod, and the next step would read the rotated secret while zot still holds the old one
func TestIdleCI(t *testing.T) {
	ctx := context.Background()
	workflow := func(name, phase string) *unstructured.Unstructured {
		w := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow",
			"metadata": map[string]any{"name": name, "namespace": "ci"}}}
		if phase != "" {
			w.Object["status"] = map[string]any{"phase": phase}
		}
		return w
	}
	dyn := func(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
		return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{workflows: "WorkflowList"}, objects...)
	}
	if ok, err := idle(ctx, fake.NewClientset(), dyn(workflow("done", "Succeeded"), workflow("broke", "Failed")), nil, "ci"); err != nil || !ok {
		t.Fatalf("no running Workflow: %v, %v", ok, err)
	}
	// A Workflow the controller has not picked up yet has no phase
	for _, phase := range []string{"Running", "Pending", ""} {
		if ok, err := idle(ctx, fake.NewClientset(), dyn(workflow("done", "Succeeded"), workflow("busy", phase)), nil, "ci"); err != nil || ok {
			t.Fatalf("a Workflow in phase %q: %v, %v", phase, ok, err)
		}
	}
	if _, err := idle(ctx, fake.NewClientset(), dyn(), nil, "nothing"); err == nil {
		t.Fatal("an unknown idle check reported idle")
	}
}

// redisExec answers paperless's queue count
type redisExec struct {
	out     string
	command *[]string
}

func (r redisExec) Exec(_ context.Context, namespace string, w workload.Ref, container string, command []string, _ io.Reader, stdout io.Writer) error {
	*r.command = append([]string{namespace, w.Name, container}, command...)
	_, err := io.WriteString(stdout, r.out)
	return err
}

func TestIdlePaperless(t *testing.T) {
	ctx := context.Background()
	var command []string
	if ok, err := idle(ctx, fake.NewClientset(), nil, redisExec{out: "0\n", command: &command}, "paperless"); err != nil || !ok {
		t.Fatalf("an empty queue: %v, %v", ok, err)
	}
	if !slices.Equal(command[:4], []string{"paperless", "paperless", "redis", "redis-cli"}) {
		t.Fatalf("ran %q", command)
	}
	if ok, err := idle(ctx, fake.NewClientset(), nil, redisExec{out: "2\n", command: &command}, "paperless"); err != nil || ok {
		t.Fatalf("two queued tasks: %v, %v", ok, err)
	}
	if _, err := idle(ctx, fake.NewClientset(), nil, redisExec{out: "ERR\n", command: &command}, "paperless"); err == nil {
		t.Fatal("a redis error reported idle")
	}
}

func TestReplicas(t *testing.T) {
	kube := fake.NewClientset(
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "grafana", Namespace: "grafana"}, Spec: appsv1.DeploymentSpec{Replicas: ptr.To[int32](2)}},
		&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "zot", Namespace: "zot"}},
	)
	if n, err := replicas(context.Background(), kube, "grafana", workload.Ref{Kind: "Deployment", Name: "grafana"}); err != nil || n != 2 {
		t.Fatalf("Deployment: %d, %v", n, err)
	}
	if n, err := replicas(context.Background(), kube, "zot", workload.Ref{Kind: "StatefulSet", Name: "zot"}); err != nil || n != 1 {
		t.Fatalf("StatefulSet without replicas: %d, %v", n, err)
	}
}

// fakeLocker replaces newLocker with a fake cluster holding grafana.admin's lock for holder
func fakeLocker(t *testing.T, holder string) *fake.Clientset {
	t.Helper()
	kube := fake.NewClientset()
	locker := &rotate.LeaseLocker{Kube: kube, Namespace: "secrets-rotation"}
	if _, _, err := locker.Lock(context.Background(), rotate.Entry{Name: "grafana.admin"}, holder, time.Minute); err != nil {
		t.Fatal(err)
	}
	previous := newLocker
	newLocker = func(*cobra.Command) (*rotate.LeaseLocker, error) { return locker, nil }
	t.Cleanup(func() { newLocker = previous })
	return kube
}

func leaseExists(t *testing.T, kube *fake.Clientset) bool {
	t.Helper()
	_, err := kube.CoordinationV1().Leases("secrets-rotation").Get(context.Background(), "rotate-grafana.admin", metav1.GetOptions{})
	return err == nil
}

func TestSecretsForceUnlockAsksFirst(t *testing.T) {
	kube := fakeLocker(t, "steven@workstation/1")
	out, err := runLab(t, "", false, "secrets", "force-unlock", "grafana.admin", "steven@workstation/1")
	if err == nil || !strings.Contains(err.Error(), "--yes") || !leaseExists(t, kube) {
		t.Fatalf("without a terminal: %v, %q", err, out)
	}
	if !strings.Contains(out, "steven@workstation/1") {
		t.Fatalf("the holder is not shown before asking: %q", out)
	}
	out, err = runLab(t, "y\n", true, "secrets", "force-unlock", "grafana.admin", "steven@workstation/1")
	if err != nil || leaseExists(t, kube) || !strings.Contains(out, "unlocked") {
		t.Fatalf("after yes: %v, %q", err, out)
	}
}

func TestSecretsForceUnlockRefusesAnotherHolder(t *testing.T) {
	kube := fakeLocker(t, "rotation-job/2")
	_, err := runLab(t, "", false, "secrets", "force-unlock", "grafana.admin", "steven@workstation/1", "--yes")
	if err == nil || !strings.Contains(err.Error(), "rotation-job/2") || !leaseExists(t, kube) {
		t.Fatalf("error = %v", err)
	}
	if _, err := runLab(t, "", false, "secrets", "force-unlock", "grafana.admn", "x", "--yes"); err == nil || !strings.Contains(err.Error(), "grafana.admin") {
		t.Fatalf("a mistyped name: %v", err)
	}
}

func TestDeployedNamespaces(t *testing.T) {
	managed := map[string]string{"pod-security.kubernetes.io/enforce": "baseline"}
	deployed := deployedNamespaces(context.Background(), fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ntfy", Labels: managed}},
		// Kargo's Project makes its namespace before (or without) the app: the sandbox's delivery group without blog
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "blog", Labels: map[string]string{"kargo.akuity.io/project": "true"}}},
	), io.Discard)
	if !deployed("ntfy") || deployed("paperless") {
		t.Fatal("deployedNamespaces does not follow the cluster's namespaces")
	}
	if deployed("blog") {
		t.Fatal("a namespace Argo CD does not manage (Kargo's, without the app) counts as deployed")
	}
}

// A failed list counts every namespace as present, and says so once
func TestDeployedNamespacesListFails(t *testing.T) {
	kube := fake.NewClientset()
	kube.PrependReactor("list", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("forbidden")
	})
	var out strings.Builder
	deployed := deployedNamespaces(context.Background(), kube, &out)
	if !deployed("ntfy") || !deployed("paperless") {
		t.Fatal("a failed list must count every namespace as present")
	}
	if strings.Count(out.String(), "cannot list the namespaces") != 1 {
		t.Fatalf("out = %q, want one line", out.String())
	}
}

// The CronJob's run waits for OpenBao: a failed login is retried until it succeeds, or returned once the wait is over
func TestRetryFor(t *testing.T) {
	calls := 0
	var log strings.Builder
	err := retryFor(context.Background(), time.Second, time.Millisecond, &log, func() error {
		if calls++; calls < 3 {
			return errors.New("log in to OpenBao with the role rotator failed")
		}
		return nil
	})
	if err != nil || calls != 3 || strings.Count(log.String(), "trying again") != 2 {
		t.Fatalf("retryFor = %v after %d calls, log %q", err, calls, log.String())
	}

	err = retryFor(context.Background(), 20*time.Millisecond, 5*time.Millisecond, io.Discard, func() error {
		return errors.New("down")
	})
	if err == nil || err.Error() != "down" {
		t.Fatalf("retryFor past its wait = %v, want the last error", err)
	}
}
