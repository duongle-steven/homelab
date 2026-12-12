package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// releaseRepo makes a git repository in a temp directory with cliff.toml, enters it and returns a git runner.
func releaseRepo(t *testing.T) func(args ...string) string {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "master")
	cliff, err := os.ReadFile("../../../cliff.toml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cliff.toml"), cliff, 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "cliff.toml")
	git("commit", "-q", "-m", "chore: cliff")
	git("tag", "prod-2026.12.12")
	t.Chdir(root)
	return git
}

func empty(git func(...string) string, message ...string) {
	args := []string{"commit", "-q", "--allow-empty"}
	for _, m := range message {
		args = append(args, "-m", m)
	}
	git(args...)
}

// releaseLab runs lab with args and returns its standard output (standard error is discarded)
func releaseLab(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestReleasePlanJSON(t *testing.T) {
	git := releaseRepo(t)
	empty(git, "feat: x")
	empty(git, "fix: y", "Upgrade: delete z once")
	out, err := releaseLab(t, "release", "plan", "--json")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var plan struct{ Version, Candidate, Notes string }
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if plan.Version != "v0.7.0" || plan.Candidate != "v0.7.0-rc.1" {
		t.Errorf("plan = %+v", plan)
	}
	if !strings.HasPrefix(plan.Notes, "## Upgrade notes\n\n- fix: y (") || !strings.Contains(plan.Notes, "delete z once") {
		t.Errorf("notes = %q", plan.Notes)
	}
	if _, err := exec.LookPath("git-cliff"); err != nil {
		t.Skip("git-cliff is not on PATH: the changelog part is not checked")
	}
	if !strings.Contains(plan.Notes, "x") || !strings.Contains(plan.Notes, "Features") {
		t.Errorf("changelog missing from notes: %q", plan.Notes)
	}
}

func TestReleasePlanAfterAFinal(t *testing.T) {
	git := releaseRepo(t)
	empty(git, "feat: x")
	git("tag", "v0.7.0")
	empty(git, "fix: y")
	out, err := releaseLab(t, "release", "plan", "--json")
	if err != nil || !strings.Contains(out, `"version":"v0.7.1"`) || !strings.Contains(out, `"candidate":"v0.7.1-rc.1"`) || !strings.Contains(out, "None.") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestReleasePlanRefusesMissingUpgrade(t *testing.T) {
	git := releaseRepo(t)
	empty(git, "feat!: y")
	sha := git("rev-parse", "--short=12", "HEAD")
	out, err := releaseLab(t, "release", "plan")
	if err == nil || !strings.Contains(err.Error(), sha) {
		t.Fatalf("want a refusal naming %s: %v\n%s", sha, err, out)
	}
}

func TestReleasePlanRefusesNothing(t *testing.T) {
	git := releaseRepo(t)
	empty(git, "feat: x")
	git("tag", "v0.7.0")
	if out, err := releaseLab(t, "release", "plan"); err == nil {
		t.Fatalf("nothing since v0.7.0 accepted:\n%s", out)
	}
}

func TestReleaseCheckPullMajorLabel(t *testing.T) {
	git := releaseRepo(t)
	base := git("rev-parse", "HEAD")
	empty(git, "chore(deps): update x to v2")
	if out, err := releaseLab(t, "release", "check-pull", "--base", base, "--labels", "sandbox,major"); err == nil {
		t.Fatalf("major without Upgrade: accepted:\n%s", out)
	}
	if out, err := releaseLab(t, "release", "check-pull", "--base", base, "--labels", "sandbox"); err != nil {
		t.Fatalf("no major label: %v\n%s", err, out)
	}
	empty(git, "chore: upgrade notes", "Upgrade: none")
	if out, err := releaseLab(t, "release", "check-pull", "--base", base, "--labels", "sandbox,major"); err != nil {
		t.Fatalf("with Upgrade: none: %v\n%s", err, out)
	}
}

func TestReleasePromotable(t *testing.T) {
	git := releaseRepo(t)
	empty(git, "feat: x")
	git("tag", "v0.7.0-rc.1")
	empty(git, "fix: y")
	git("tag", "v0.7.0-rc.2")
	out, err := releaseLab(t, "release", "promotable", "v0.7.0-rc.2")
	if err != nil || strings.TrimSpace(out) != "v0.7.0" {
		t.Fatalf("rc.2: %v %q", err, out)
	}
	// superseded: not a failure (the newer candidate promotes itself), so nothing printed and exit 0
	out, err = releaseLab(t, "release", "promotable", "v0.7.0-rc.1")
	if err != nil || strings.TrimSpace(out) != "" {
		t.Fatalf("rc.1 superseded: %v %q", err, out)
	}
	// released on this candidate's commit (a promote re-run after the tag was made): print it, so promote resumes
	git("tag", "v0.7.0")
	out, err = releaseLab(t, "release", "promotable", "v0.7.0-rc.2")
	if err != nil || strings.TrimSpace(out) != "v0.7.0" {
		t.Fatalf("rc.2 already released on its commit: %v %q", err, out)
	}
	out, err = releaseLab(t, "release", "promotable", "v0.7.0-rc.1")
	if err != nil || strings.TrimSpace(out) != "" {
		t.Fatalf("rc.1 with v0.7.0 on another commit: %v %q", err, out)
	}
	// any other error fails, so the job fails and re-running it is offered
	if _, err := releaseLab(t, "release", "promotable", "v0.7.0-rc.9"); err == nil {
		t.Fatal("a candidate tag that does not exist passed")
	}
	if _, err := releaseLab(t, "release", "promotable", "v0.7.0"); err == nil {
		t.Fatal("a final passed as a candidate")
	}
}

func TestReleaseNotes(t *testing.T) {
	git := releaseRepo(t)
	empty(git, "feat: x", "Upgrade: run a")
	git("tag", "v0.7.0")
	empty(git, "fix: y", "Upgrade: run b")
	git("tag", "v0.7.1")
	out, err := releaseLab(t, "release", "notes", "--from", "v0.7.0", "--to", "v0.7.1")
	if err != nil || !strings.Contains(out, "run b") || strings.Contains(out, "run a") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err = releaseLab(t, "release", "notes", "--from", "", "--to", "v0.7.1")
	if err != nil || !strings.Contains(out, "run a") || !strings.Contains(out, "run b") {
		t.Fatalf("%v\n%s", err, out)
	}
}
