package release

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type repo struct {
	t    *testing.T
	root string
	n    int
}

func newRepo(t *testing.T) *repo {
	r := &repo{t: t, root: t.TempDir()}
	r.git("init", "-q", "-b", "master")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit makes a commit with the message and returns its SHA.
func (r *repo) commit(message string) string {
	r.t.Helper()
	r.n++
	name := fmt.Sprintf("file%d", r.n) // one file per commit, so branches merge cleanly
	if err := os.WriteFile(filepath.Join(r.root, name), []byte("x"), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git("add", name)
	r.git("commit", "-q", "-m", message)
	return r.git("rev-parse", "HEAD")
}

func TestBase(t *testing.T) {
	r := newRepo(t)
	r.commit("one")
	r.git("tag", "v0.0.8") // upstream's old tag: below First, ignored
	r.git("tag", "v0.0.7-alpha")
	prod := r.commit("two")
	r.git("tag", "prod-2026.12.11")
	r.commit("three")
	r.git("tag", "prod-2026.12.12")
	r.commit("four")
	from, last, err := Base(r.root)
	if err != nil || last != nil || from != "prod-2026.12.12" {
		t.Fatalf("Base = %q %v %v, want prod-2026.12.12 nil", from, last, err)
	}
	_ = prod
	r.git("tag", "v0.8.0")
	r.commit("five")
	r.git("tag", "v0.9.0-rc.1")
	from, last, err = Base(r.root)
	if err != nil || last == nil || last.String() != "v0.8.0" || from != "v0.8.0" {
		t.Fatalf("Base = %q %v %v, want v0.8.0", from, last, err)
	}
	r2 := newRepo(t)
	r2.commit("only")
	from, last, err = Base(r2.root)
	if err != nil || from != "" || last != nil {
		t.Fatalf("Base with no tags = %q %v %v", from, last, err)
	}
}

func TestLastFinalOrdersBySemver(t *testing.T) {
	r := newRepo(t)
	r.commit("a")
	r.git("tag", "v0.10.0")
	r.commit("b")
	r.git("tag", "v0.11.0")
	got, err := LastFinal(r.root)
	if err != nil || got != "v0.11.0" {
		t.Fatalf("LastFinal = %q %v", got, err)
	}
}

func TestCandidate(t *testing.T) {
	r := newRepo(t)
	r.commit("a")
	v := Version{0, 8, 0, 0}
	c, err := Candidate(r.root, v)
	if err != nil || c.String() != "v0.8.0-rc.1" {
		t.Fatalf("Candidate = %v %v", c, err)
	}
	r.git("tag", c.String())
	if _, err := Candidate(r.root, v); err == nil || !strings.Contains(err.Error(), "re-run") {
		t.Fatalf("HEAD already carries rc.1: %v", err)
	}
	r.commit("b")
	c, err = Candidate(r.root, v)
	if err != nil || c.String() != "v0.8.0-rc.2" {
		t.Fatalf("Candidate on a new commit = %v %v", c, err)
	}
	r.git("tag", "v0.8.0-rc.10", "HEAD~1")
	c, err = Candidate(r.root, v)
	if err != nil || c.String() != "v0.8.0-rc.11" {
		t.Fatalf("Candidate after rc.10 = %v %v", c, err)
	}
}

func TestPromotableRefusesASupersededCandidate(t *testing.T) {
	tags := []string{"v0.0.8", "prod-2026.12.12", "v0.8.0-rc.1", "v0.8.0-rc.2", "v0.7.9"}
	rc1, rc2 := Version{0, 8, 0, 1}, Version{0, 8, 0, 2}
	if err := Promotable(tags, rc1); !errors.Is(err, ErrSuperseded) {
		t.Errorf("rc.1 beside rc.2: %v", err)
	}
	if err := Promotable(tags, rc2); err != nil {
		t.Errorf("rc.2: %v", err)
	}
	tags = append(tags, "v0.8.0")
	for _, rc := range []Version{rc1, rc2} {
		if err := Promotable(tags, rc); !errors.Is(err, ErrReleased) {
			t.Errorf("%s beside v0.8.0: %v", rc, err)
		}
	}
	if err := Promotable(tags, Version{0, 8, 0, 0}); err == nil {
		t.Error("a final is not a candidate")
	}
}

func TestCommitsSkipsMerges(t *testing.T) {
	r := newRepo(t)
	base := r.commit("base")
	r.git("switch", "-q", "-c", "topic")
	r.commit("feat: on topic\n\nUpgrade: run x\n  then y")
	r.git("switch", "-q", "master")
	r.commit("fix: on master")
	r.git("merge", "-q", "--no-ff", "-m", "Merge topic", "topic")
	commits, err := Commits(r.root, base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, c := range commits {
		subjects = append(subjects, c.Subject)
	}
	if len(commits) != 2 || strings.Contains(strings.Join(subjects, "|"), "Merge") {
		t.Fatalf("Commits = %q", subjects)
	}
	for _, c := range commits {
		if c.Subject == "feat: on topic" && c.Body != "Upgrade: run x\n  then y" {
			t.Errorf("body = %q", c.Body)
		}
	}
}
