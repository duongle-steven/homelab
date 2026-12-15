package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/cli/internal/env"
	"github.com/duongle-steven/homelab/cli/internal/release"
	"github.com/spf13/cobra"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func externalSecret() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetAPIVersion("external-secrets.io/v1")
	u.SetKind("ExternalSecret")
	u.SetNamespace("argocd")
	u.SetName("argocd-repo-forgejo")
	return u
}

func TestRefreshArgoCDCredential(t *testing.T) {
	kube := fake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "argocd", Name: "argocd-repo-forgejo"},
		Data:       map[string][]byte{"password": []byte("old")},
	})
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{externalSecrets: "ExternalSecretList"}, externalSecret())
	// External Secrets answers the force-sync annotation by rewriting the Secret
	dyn.PrependReactor("patch", "externalsecrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		_, err := kube.CoreV1().Secrets("argocd").Update(context.Background(), &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: "argocd", Name: "argocd-repo-forgejo"},
			Data:       map[string][]byte{"password": []byte("new")},
		}, metav1.UpdateOptions{})
		return true, externalSecret(), err
	})
	if err := refreshArgoCDCredential(context.Background(), kube, dyn, "new", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	patched := false
	for _, a := range dyn.Actions() {
		patched = patched || a.GetVerb() == "patch"
	}
	if !patched {
		t.Fatal("the ExternalSecret was not force-synced")
	}
}

func TestRefreshArgoCDCredentialSkipsACurrentSecret(t *testing.T) {
	kube := fake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "argocd", Name: "argocd-repo-forgejo"},
		Data:       map[string][]byte{"password": []byte("same")},
	})
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{externalSecrets: "ExternalSecretList"}, externalSecret())
	if err := refreshArgoCDCredential(context.Background(), kube, dyn, "same", time.Second); err != nil {
		t.Fatal(err)
	}
	if n := len(dyn.Actions()); n != 0 {
		t.Fatalf("%d calls for a current Secret", n)
	}
}

func TestRefreshArgoCDCredentialTimesOut(t *testing.T) {
	kube := fake.NewClientset()
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{externalSecrets: "ExternalSecretList"}, externalSecret())
	if err := refreshArgoCDCredential(context.Background(), kube, dyn, "new", 2*time.Second); err == nil {
		t.Fatal("no error while the Secret never got the token")
	}
}

func TestRetryUntil(t *testing.T) {
	calls := 0
	err := retryUntil(context.Background(), 10*time.Millisecond, "OpenBao", func() error {
		calls++
		if calls < 3 {
			return errors.New("not yet")
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("retryUntil() = %v after %d calls", err, calls)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err = retryUntil(ctx, 10*time.Millisecond, "OpenBao", func() error { return errors.New("sealed") })
	if err == nil || !strings.Contains(err.Error(), "OpenBao") || !strings.Contains(err.Error(), "sealed") {
		t.Fatalf("retryUntil() after the deadline = %v", err)
	}
}

// On a first install Argo CD creates the ExternalSecret only after its first sync: the refresh waits for it
func TestRefreshArgoCDCredentialWaitsForTheExternalSecret(t *testing.T) {
	kube := fake.NewClientset()
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{externalSecrets: "ExternalSecretList"})
	dyn.PrependReactor("patch", "externalsecrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		// A patch before Argo CD created the ExternalSecret is NotFound, as on a real API server
		if _, err := dyn.Tracker().Get(externalSecrets, "argocd", "argocd-repo-forgejo"); err != nil {
			return true, nil, err
		}
		_, err := kube.CoreV1().Secrets("argocd").Create(context.Background(), &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: "argocd", Name: "argocd-repo-forgejo"},
			Data:       map[string][]byte{"password": []byte("new")},
		}, metav1.CreateOptions{})
		return true, externalSecret(), err
	})
	go func() {
		time.Sleep(1500 * time.Millisecond)
		_, _ = dyn.Resource(externalSecrets).Namespace("argocd").Create(context.Background(), externalSecret(), metav1.CreateOptions{})
	}()
	if err := refreshArgoCDCredential(context.Background(), kube, dyn, "new", 10*time.Second); err != nil {
		t.Fatal(err)
	}
}

// just infra deploy passes the commit it started from to verify and push: a checkout that moved during the apply (a git
// pull) must not deploy a commit other than the one applied
func TestSameCommit(t *testing.T) {
	if err := sameCommit("abc", ""); err != nil {
		t.Fatalf("no --commit: %v", err)
	}
	if err := sameCommit("abc", "abc"); err != nil {
		t.Fatalf("the same commit: %v", err)
	}
	if err := sameCommit("def", "abc"); err == nil || !strings.Contains(err.Error(), "moved") {
		t.Fatalf("a moved checkout: %v", err)
	}
}

// pushCmd is push's flags around pushCommit, with args set
func pushCmd(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{}
	cmd.Flags().String("break-glass", "", "")
	cmd.Flags().String("commit", "", "")
	cmd.Flags().String("version", "", "")
	cmd.SetOut(io.Discard)
	cmd.SetContext(context.Background())
	if err := cmd.Flags().Parse(args); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// cleanRepo is a checkout with one commit, whose origin cannot be reached (GitHub is down)
func cleanRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "master"},
		{"remote", "add", "origin", "https://unreachable.invalid/homelab.git"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "fix"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return dir, strings.TrimSpace(string(head))
}

// step 10e's design, decision 10 (docs/superpowers/specs/2026-10-21-*)
func TestPushCommitBreakGlass(t *testing.T) {
	root, head := cleanRepo(t)
	production, sandbox := env.Env{Name: "production", Root: root}, env.Env{Name: "sandbox", Root: root}
	verified := false
	verify := func(*cobra.Command, env.Env) (string, error) { verified = true; return "verified", nil }

	if got, err := pushCommit(pushCmd(t), production, verify); err != nil || got != "verified" || !verified {
		t.Fatalf("without --break-glass: %q, %v, verified %v", got, err, verified)
	}
	verified = false
	got, err := pushCommit(pushCmd(t, "--break-glass=GitHub outage"), production, verify)
	if err != nil || got != head || verified {
		t.Fatalf("--break-glass: %q, %v, verified %v; want %s without verify", got, err, verified, head)
	}
	if _, err := pushCommit(pushCmd(t, "--break-glass=  "), production, verify); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("an empty reason: %v", err)
	}
	if _, err := pushCommit(pushCmd(t, "--break-glass=x"), sandbox, verify); err == nil || !strings.Contains(err.Error(), "production") {
		t.Fatalf("the sandbox: %v", err)
	}
	if _, err := pushCommit(pushCmd(t, "--break-glass=x", "--commit=0123456789abcdef"), production, verify); err == nil || !strings.Contains(err.Error(), "moved") {
		t.Fatalf("another commit than just infra deploy's: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root, "add", "file").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := pushCommit(pushCmd(t, "--break-glass=x"), production, verify); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("a dirty checkout: %v", err)
	}
}

// --break-glass checks no proof and GitHub, down, could not record --skip-proof's reason: the two are refused together
// instead of the skip being ignored (12a-2)
func TestBreakGlassRefusesSkipProof(t *testing.T) {
	for _, sub := range []string{"verify", "push"} {
		_, err := runLab(t, "", false, "infra", "forgejo", sub, "--break-glass=GitHub outage", "--skip-proof=no testbed")
		if err == nil || !strings.Contains(err.Error(), "break-glass") || !strings.Contains(err.Error(), "skip-proof") {
			t.Errorf("%s: err = %v, want both flags refused together", sub, err)
		}
	}
}

// A release is a final: a candidate is refused before any API call
func TestVersionFlagRefusesACandidate(t *testing.T) {
	for _, sub := range []string{"verify", "push"} {
		_, err := runLab(t, "", false, "infra", "forgejo", sub, "--version", "v0.8.0-rc.1")
		if err == nil || !strings.Contains(err.Error(), "candidate") {
			t.Errorf("%s: %v", sub, err)
		}
		_, err = runLab(t, "", false, "infra", "forgejo", sub, "--version", "0.8.0")
		if err == nil || !strings.Contains(err.Error(), "release tag") {
			t.Errorf("%s without v: %v", sub, err)
		}
	}
	if _, err := runLab(t, "", false, "infra", "forgejo", "verify", "--env", "sandbox", "--version", "v0.8.0"); err == nil {
		t.Error("--version outside production accepted")
	}
}

// The running version is the highest v* on Forgejo: one minor at a time, never down, and never without Forgejo
func TestVersionOrderFromForgejo(t *testing.T) {
	root, head := cleanRepo(t)
	e := env.Env{Name: "production", Root: root}
	verified := false
	src := releaseSources{
		verify: func(context.Context, string, string, release.Version) (string, error) {
			verified = true
			return head, nil
		},
		forgejo: func(context.Context, env.Env) (string, []string, error) {
			return head, []string{"v0.8.1", "v0.8.0", "prod-2026.12.12"}, nil
		},
	}
	_, err := verifyRelease(pushCmd(t), e, release.Version{Minor: 10}, "owner/homelab", src)
	if err == nil || !strings.Contains(err.Error(), "skips a minor") || !verified {
		t.Fatalf("v0.10.0 after v0.8.1: %v (verified %v)", err, verified)
	}
	if _, err := verifyRelease(pushCmd(t), e, release.Version{Minor: 8}, "owner/homelab", src); err == nil || !strings.Contains(err.Error(), "below") {
		t.Fatalf("v0.8.0 after v0.8.1: %v", err)
	}
	src.forgejo = func(context.Context, env.Env) (string, []string, error) {
		return "", nil, errors.New("connection refused")
	}
	if _, err := verifyRelease(pushCmd(t), e, release.Version{Minor: 8}, "owner/homelab", src); err == nil || !strings.Contains(err.Error(), "running version") {
		t.Fatalf("Forgejo unreachable: %v", err)
	}
	if out, err := exec.Command("git", "-C", root, "tag", "v0.8.1").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := releaseOrder(io.Discard, root, release.Version{Minor: 9}, []string{"v0.8.1"}); err != nil {
		t.Fatalf("v0.9.0 after v0.8.1: %v", err)
	}
	if err := releaseOrder(io.Discard, root, release.Version{Minor: 10}, nil); err != nil {
		t.Fatalf("nothing deployed by tag: %v", err)
	}
}

// --break-glass --version deploys the local tag's commit only, asking no GitHub
func TestBreakGlassVersionChecksTheLocalTag(t *testing.T) {
	root, head := cleanRepo(t)
	production := env.Env{Name: "production", Root: root}
	verify := func(*cobra.Command, env.Env) (string, error) { t.Fatal("GitHub asked"); return "", nil }
	git := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := pushCommit(pushCmd(t, "--break-glass=x", "--version=v0.8.0"), production, verify); err == nil || !strings.Contains(err.Error(), "v0.8.0") {
		t.Fatalf("no local tag: %v", err)
	}
	git("tag", "v0.8.0")
	if got, err := pushCommit(pushCmd(t, "--break-glass=x", "--version=v0.8.0"), production, verify); err != nil || got != head {
		t.Fatalf("the tag at HEAD: %q, %v", got, err)
	}
	git("commit", "-q", "--allow-empty", "-m", "after")
	if _, err := pushCommit(pushCmd(t, "--break-glass=x", "--version=v0.8.0"), production, verify); err == nil || !strings.Contains(err.Error(), "git checkout v0.8.0") {
		t.Fatalf("the tag elsewhere: %v", err)
	}
}

// verify and push read GitHub with a token when the workstation has one, from the environment or gh's login, and
// without one otherwise (the repository is public)
func TestGitHubToken(t *testing.T) {
	bin := t.TempDir()
	gh := filepath.Join(bin, "gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\n[ \"$*\" = \"auth token\" ] && echo from-gh\n"), 0o755); err != nil { //#nosec G306 -- a test's fake executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, tc := range []struct{ github, gh, want string }{
		{"from-env", "other", "from-env"},
		{"", "from-gh-env", "from-gh-env"},
		{"", "", "from-gh"},
	} {
		t.Setenv("GITHUB_TOKEN", tc.github)
		t.Setenv("GH_TOKEN", tc.gh)
		if got := githubToken(context.Background()); got != tc.want {
			t.Errorf("GITHUB_TOKEN %q GH_TOKEN %q: %q, want %q", tc.github, tc.gh, got, tc.want)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if got := githubToken(context.Background()); got != "" {
		t.Errorf("no token anywhere: %q, want none", got)
	}
}
