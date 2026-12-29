package cli

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestOpenBaoInstalled(t *testing.T) {
	if got, err := openBaoInstalled(context.Background(), fake.NewClientset(), io.Discard); got || err != nil {
		t.Errorf("an empty cluster: %v, %v", got, err)
	}
	kube := fake.NewClientset(&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "openbao", Namespace: "openbao"}})
	if got, err := openBaoInstalled(context.Background(), kube, io.Discard); !got || err != nil {
		t.Errorf("a cluster with OpenBao: %v, %v", got, err)
	}
}

func TestWritesFrom(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	file := filepath.Join(root, "f")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("1")
	run("add", "f")
	run("commit", "-qm", "one")
	head := run("rev-parse", "HEAD")

	refused := func(commit, says string) {
		t.Helper()
		if err := writesFrom(root, commit); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("writesFrom(%q) = %v, want %q", commit, err, says)
		}
	}
	refused("", "is no release")
	run("tag", "v1.2.3-rc.1")
	refused("", "is no release")
	refused(strings.Repeat("0", 40), "the checkout moved")
	if err := writesFrom(root, head); err != nil {
		t.Errorf("the commit the deploy names: %v", err)
	}
	run("tag", "v1.2.3")
	if err := writesFrom(root, ""); err != nil {
		t.Errorf("at a release's tag: %v", err)
	}
	write("2")
	refused("", "uncommitted changes")
	refused(head, "uncommitted changes")
}
