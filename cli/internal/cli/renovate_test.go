package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeActions answers GitHub's workflow and runs endpoints for owner/repo's renovate.yaml
// fakeScheduledRun is one scheduled run of the workflow and its job renovate's conclusion (skipped when the gate said
// no, as before RENOVATE_ON_ACTIONS is set)
type fakeScheduledRun struct {
	started time.Time
	job     string
}

// fakeActions answers GitHub's API for workflow renovate.yaml: its state and its scheduled runs, newest first
func fakeActions(t *testing.T, state string, runs []fakeScheduledRun, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			http.Error(w, `{"message":"nope"}`, status)
			return
		}
		switch {
		case r.URL.Path == "/repos/owner/repo/actions/workflows/renovate.yaml":
			_, _ = fmt.Fprintf(w, `{"id":1,"state":%q}`, state)
		case r.URL.Path == "/repos/owner/repo/actions/workflows/renovate.yaml/runs":
			if r.URL.Query().Get("event") != "schedule" || r.URL.Query().Get("status") != "completed" {
				t.Errorf("runs asked without event=schedule&status=completed: %s", r.URL.RawQuery)
			}
			var list []string
			for i, run := range runs {
				list = append(list, fmt.Sprintf(`{"id":%d,"run_started_at":%q}`, 100+i, run.started.Format(time.RFC3339)))
			}
			_, _ = fmt.Fprintf(w, `{"total_count":%d,"workflow_runs":[%s]}`, len(runs), strings.Join(list, ","))
		case strings.HasPrefix(r.URL.Path, "/repos/owner/repo/actions/runs/"):
			var id int
			_, _ = fmt.Sscanf(r.URL.Path, "/repos/owner/repo/actions/runs/%d/jobs", &id)
			if id < 100 || id-100 >= len(runs) {
				http.NotFound(w, r)
				return
			}
			_, _ = fmt.Fprintf(w, `{"jobs":[{"name":"gate","conclusion":"success"},{"name":"renovate","conclusion":%q}]}`, runs[id-100].job)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func ran(ago time.Duration, job string) fakeScheduledRun {
	return fakeScheduledRun{started: time.Now().Add(-ago), job: job}
}

func watch(t *testing.T, srv *httptest.Server) (string, error) {
	t.Helper()
	t.Setenv("GITHUB_API_URL", srv.URL)
	return releaseLab(t, "renovate", "watch", "--repository", "owner/repo", "--workflow", "renovate.yaml", "--max-age", "26h")
}

func TestRenovateWatchHealthy(t *testing.T) {
	out, err := watch(t, fakeActions(t, "active", []fakeScheduledRun{ran(3*time.Hour, "success")}, http.StatusOK))
	if err != nil {
		t.Fatalf("healthy workflow failed: %v", err)
	}
	if !strings.HasPrefix(out, "workflow renovate.yaml: active, last success ") {
		t.Errorf("output %q", out)
	}
}

func TestRenovateWatchStale(t *testing.T) {
	_, err := watch(t, fakeActions(t, "active", []fakeScheduledRun{ran(27*time.Hour, "success")}, http.StatusOK))
	if err == nil || !strings.Contains(err.Error(), "older than 26h") {
		t.Errorf("a success 27h ago: %v", err)
	}
}

func TestRenovateWatchNever(t *testing.T) {
	out, err := watch(t, fakeActions(t, "active", nil, http.StatusOK))
	if err == nil || !strings.Contains(out, "last success never") {
		t.Errorf("no success at all: %v, %q", err, out)
	}
}

func TestRenovateWatchDisabled(t *testing.T) {
	_, err := watch(t, fakeActions(t, "disabled_inactivity", []fakeScheduledRun{ran(time.Hour, "success")}, http.StatusOK))
	if err == nil || !strings.Contains(err.Error(), "disabled_inactivity") {
		t.Errorf("a disabled workflow: %v", err)
	}
}

// A rate limit or a renamed workflow is a failure, never a healthy report
func TestRenovateWatchAPIErrors(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		if _, err := watch(t, fakeActions(t, "active", nil, status)); err == nil {
			t.Errorf("GitHub answering %d passed", status)
		}
	}
}

// A scheduled run whose gate said no (RENOVATE_ON_ACTIONS unset: the job renovate skipped) or whose Renovate failed is
// no success: the newest run where Renovate itself succeeded counts, and none at all means never (the final review)
func TestRenovateWatchOnlyRenovateItself(t *testing.T) {
	out, err := watch(t, fakeActions(t, "active", []fakeScheduledRun{ran(time.Hour, "skipped"), ran(4*time.Hour, "failure"), ran(30*time.Hour, "success")}, http.StatusOK))
	if err == nil || !strings.Contains(err.Error(), "older than 26h") {
		t.Errorf("the newest real success is 30h old: %v, %q", err, out)
	}
	out, err = watch(t, fakeActions(t, "active", []fakeScheduledRun{ran(time.Hour, "skipped"), ran(4*time.Hour, "skipped")}, http.StatusOK))
	if err == nil || !strings.Contains(out, "last success never") {
		t.Errorf("only gated-off runs: %v, %q", err, out)
	}
	if _, err = watch(t, fakeActions(t, "active", []fakeScheduledRun{ran(time.Hour, "skipped"), ran(4*time.Hour, "success")}, http.StatusOK)); err != nil {
		t.Errorf("a real success 4h ago behind a skipped run: %v", err)
	}
}
