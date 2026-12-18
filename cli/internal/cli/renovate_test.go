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
func fakeActions(t *testing.T, state string, lastSuccess *time.Time, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			http.Error(w, `{"message":"nope"}`, status)
			return
		}
		switch r.URL.Path {
		case "/repos/owner/repo/actions/workflows/renovate.yaml":
			_, _ = fmt.Fprintf(w, `{"id":1,"state":%q}`, state)
		case "/repos/owner/repo/actions/workflows/renovate.yaml/runs":
			if r.URL.Query().Get("status") != "success" {
				t.Errorf("runs asked without status=success: %s", r.URL.RawQuery)
			}
			if lastSuccess == nil {
				_, _ = fmt.Fprint(w, `{"total_count":0,"workflow_runs":[]}`)
				return
			}
			_, _ = fmt.Fprintf(w, `{"total_count":1,"workflow_runs":[{"id":2,"run_started_at":%q}]}`, lastSuccess.Format(time.RFC3339))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func watch(t *testing.T, srv *httptest.Server) (string, error) {
	t.Helper()
	t.Setenv("GITHUB_API_URL", srv.URL)
	return releaseLab(t, "renovate", "watch", "--repository", "owner/repo", "--workflow", "renovate.yaml", "--max-age", "26h")
}

func TestRenovateWatchHealthy(t *testing.T) {
	started := time.Now().Add(-3 * time.Hour)
	out, err := watch(t, fakeActions(t, "active", &started, http.StatusOK))
	if err != nil {
		t.Fatalf("healthy workflow failed: %v", err)
	}
	if !strings.HasPrefix(out, "workflow renovate.yaml: active, last success ") {
		t.Errorf("output %q", out)
	}
}

func TestRenovateWatchStale(t *testing.T) {
	started := time.Now().Add(-27 * time.Hour)
	_, err := watch(t, fakeActions(t, "active", &started, http.StatusOK))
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
	started := time.Now().Add(-time.Hour)
	_, err := watch(t, fakeActions(t, "disabled_inactivity", &started, http.StatusOK))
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
