package guard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/cli/internal/release"
)

// releaseFake serves what VerifyRelease reads: check runs by "<sha> <name>", releases and tag commits by tag, workflow
// runs by head sha, and job conclusions by run id and job name.
type releaseFake struct {
	checks   map[string][]run
	releases map[string]Release
	tags     map[string]string
	runs     map[string][]WorkflowRun
	jobs     map[int64]map[string]string
}

func (f releaseFake) client(t *testing.T) GitHub {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/repos/owner/homelab/")
		parts := strings.Split(path, "/")
		switch {
		case len(parts) == 3 && parts[0] == "commits" && parts[2] == "check-runs":
			_ = json.NewEncoder(w).Encode(map[string]any{"check_runs": f.checks[parts[1]+" "+r.URL.Query().Get("check_name")]})
		case len(parts) == 3 && parts[0] == "releases" && parts[1] == "tags":
			rel, ok := f.releases[parts[2]]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(rel)
		case len(parts) == 2 && parts[0] == "commits":
			sha, ok := f.tags[parts[1]]
			if !ok {
				http.Error(w, `{"message":"No commit found for SHA"}`, http.StatusUnprocessableEntity)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case path == "actions/runs":
			if r.URL.Query().Get("event") != "push" {
				t.Errorf("workflow runs asked without event=push: %s", r.URL)
			}
			runs := f.runs[r.URL.Query().Get("head_sha")]
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": len(runs), "workflow_runs": runs})
		case len(parts) == 4 && parts[0] == "actions" && parts[1] == "runs" && parts[3] == "jobs":
			id, _ := strconv.ParseInt(parts[2], 10, 64)
			var jobs []map[string]string
			for name, conclusion := range f.jobs[id] {
				jobs = append(jobs, map[string]string{"name": name, "status": "completed", "conclusion": conclusion})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": len(jobs), "jobs": jobs})
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return GitHub{BaseURL: server.URL, HTTP: server.Client()}
}

const rcWorkflow = ".github/workflows/sandbox-rc.yaml"

// proven is a fake where v0.7.0 on head is a published release proved by sandbox-rc on v0.7.0-rc.2.
func proven(head string) releaseFake {
	return releaseFake{
		checks:   map[string][]run{head + " checks": success(1)},
		releases: map[string]Release{"v0.7.0": {URL: "https://github.com/owner/homelab/releases/tag/v0.7.0"}},
		tags:     map[string]string{"v0.7.0": head},
		runs: map[string][]WorkflowRun{head: {
			{ID: 7, HeadBranch: "v0.7.0-rc.2", Event: "push", Path: rcWorkflow, Status: "completed", Conclusion: "success"},
		}},
		jobs: map[int64]map[string]string{7: {"sandbox": "success", "promote": "success"}},
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

var v070 = release.Version{Major: 0, Minor: 7}

func verifyRelease(t *testing.T, clone string, f releaseFake) (string, error) {
	t.Helper()
	return VerifyRelease(context.Background(), clone, "owner/homelab", v070, f.client(t))
}

func wantRefused(t *testing.T, err error, substrings ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("refusal expected")
	}
	for _, s := range substrings {
		if !strings.Contains(err.Error(), s) {
			t.Fatalf("error %q lacks %q", err, s)
		}
	}
}

func TestVerifyRelease(t *testing.T) {
	clone, head := repos(t)
	gitIn(t, clone, "tag", "v0.7.0")
	got, err := verifyRelease(t, clone, proven(head))
	if err != nil || got != head {
		t.Fatalf("VerifyRelease = %q, %v", got, err)
	}
}

func TestVerifyReleaseRefusesAPrerelease(t *testing.T) {
	clone, head := repos(t)
	gitIn(t, clone, "tag", "v0.7.0")
	f := proven(head)
	f.releases["v0.7.0"] = Release{Prerelease: true}
	_, err := verifyRelease(t, clone, f)
	wantRefused(t, err, "v0.7.0", "prerelease")
	delete(f.releases, "v0.7.0")
	_, err = verifyRelease(t, clone, f)
	wantRefused(t, err, "v0.7.0", "no GitHub Release")
	f.releases["v0.7.0"] = Release{Draft: true}
	_, err = verifyRelease(t, clone, f)
	wantRefused(t, err, "draft")
}

func TestVerifyReleaseRefusesAnotherWorkflowsSandbox(t *testing.T) {
	clone, head := repos(t)
	gitIn(t, clone, "tag", "v0.7.0")
	for name, r := range map[string]WorkflowRun{
		"sandbox-label":  {ID: 7, HeadBranch: "v0.7.0-rc.2", Event: "push", Path: ".github/workflows/sandbox-label.yaml", Status: "completed", Conclusion: "success"},
		"dispatch":       {ID: 7, HeadBranch: "v0.7.0-rc.2", Event: "workflow_dispatch", Path: rcWorkflow, Status: "completed", Conclusion: "success"},
		"another tag":    {ID: 7, HeadBranch: "v0.6.0-rc.1", Event: "push", Path: rcWorkflow, Status: "completed", Conclusion: "success"},
		"a branch":       {ID: 7, HeadBranch: "master", Event: "push", Path: rcWorkflow, Status: "completed", Conclusion: "success"},
		"failed":         {ID: 7, HeadBranch: "v0.7.0-rc.2", Event: "push", Path: rcWorkflow, Status: "completed", Conclusion: "failure"},
		"running":        {ID: 7, HeadBranch: "v0.7.0-rc.2", Event: "push", Path: rcWorkflow, Status: "in_progress"},
		"rc prefix only": {ID: 7, HeadBranch: "v0.7.0-rc.2x", Event: "push", Path: rcWorkflow, Status: "completed", Conclusion: "success"},
	} {
		t.Run(name, func(t *testing.T) {
			f := proven(head)
			f.runs[head] = []WorkflowRun{r}
			f.checks[head+" sandbox"] = success(5) // a sandbox check from elsewhere never counts
			_, err := verifyRelease(t, clone, f)
			wantRefused(t, err, "sandbox-rc")
		})
	}
	t.Run("job sandbox not success", func(t *testing.T) {
		f := proven(head)
		f.jobs[7] = map[string]string{"sandbox": "skipped", "promote": "success"}
		_, err := verifyRelease(t, clone, f)
		wantRefused(t, err, "sandbox-rc")
	})
}

func TestVerifyReleaseAcceptsARerun(t *testing.T) {
	clone, head := repos(t)
	gitIn(t, clone, "tag", "v0.7.0")
	f := proven(head)
	// the first attempt failed; the run object carries the newest attempt's conclusion
	f.runs[head] = []WorkflowRun{{ID: 7, HeadBranch: "v0.7.0-rc.2", Event: "push", Path: rcWorkflow, Status: "completed", Conclusion: "success", Attempt: 2}}
	if _, err := verifyRelease(t, clone, f); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyReleaseRefusesALocalTagElsewhere(t *testing.T) {
	clone, head := repos(t)
	gitIn(t, clone, "tag", "v0.7.0")
	if err := os.WriteFile(filepath.Join(clone, "file"), []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, clone, "commit", "-qam", "two")
	_, err := verifyRelease(t, clone, proven(gitIn(t, clone, "rev-parse", "HEAD")))
	wantRefused(t, err, "v0.7.0", "git checkout v0.7.0")
	_ = head
	clone2, _ := repos(t)
	_, err = verifyRelease(t, clone2, proven("x"))
	wantRefused(t, err, "v0.7.0", "git fetch")
}

func TestVerifyReleaseRefusesHEADNotTheTag(t *testing.T) {
	clone, head := repos(t)
	gitIn(t, clone, "tag", "v0.7.0")
	f := proven(head)
	f.tags["v0.7.0"] = "0000000000000000000000000000000000000000"
	_, err := verifyRelease(t, clone, f)
	wantRefused(t, err, "GitHub's v0.7.0")
	delete(f.tags, "v0.7.0")
	_, err = verifyRelease(t, clone, f)
	wantRefused(t, err, "GitHub has no tag v0.7.0")
}

func TestVerifyReleaseChecksOnTheSameTree(t *testing.T) {
	clone, base := repos(t)
	gitIn(t, clone, "switch", "-q", "-c", "topic")
	if err := os.WriteFile(filepath.Join(clone, "other"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, clone, "add", "other")
	gitIn(t, clone, "commit", "-qm", "topic")
	topic := gitIn(t, clone, "rev-parse", "HEAD")
	gitIn(t, clone, "switch", "-q", "master")
	gitIn(t, clone, "merge", "-q", "--no-ff", "-m", "merge", "topic")
	head := gitIn(t, clone, "rev-parse", "HEAD")
	gitIn(t, clone, "tag", "v0.7.0")
	f := proven(head)
	delete(f.checks, head+" checks")
	f.checks[topic+" checks"] = success(3)
	if _, err := verifyRelease(t, clone, f); err != nil {
		t.Fatalf("checks on the second parent with the same tree: %v", err)
	}
	// master moved since the branch: the merge's tree is not the branch's
	gitIn(t, clone, "tag", "-d", "v0.7.0")
	gitIn(t, clone, "reset", "-q", "--hard", base)
	if err := os.WriteFile(filepath.Join(clone, "third"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, clone, "add", "third")
	gitIn(t, clone, "commit", "-qm", "on master")
	gitIn(t, clone, "merge", "-q", "--no-ff", "-m", "merge", "topic")
	head = gitIn(t, clone, "rev-parse", "HEAD")
	gitIn(t, clone, "tag", "v0.7.0")
	f = proven(head)
	delete(f.checks, head+" checks")
	f.checks[topic+" checks"] = success(3)
	_, err := verifyRelease(t, clone, f)
	wantRefused(t, err, "checks")
}
