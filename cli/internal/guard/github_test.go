package guard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A token raises GitHub's limit from 60 requests an hour per address to 5000: a deploy whose verify and push walk
// several commits ran out of the anonymous quota (release 6, 2026-12-13)
func TestGitHubSendsItsToken(t *testing.T) {
	for _, tc := range []struct{ token, want string }{{"secret", "Bearer secret"}, {"", ""}} {
		var got string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"check_runs":[]}`))
		}))
		g := GitHub{BaseURL: srv.URL, HTTP: srv.Client(), Token: tc.token}
		if _, err := g.LatestRun(context.Background(), "o/r", "abc", "checks"); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if got != tc.want {
			t.Errorf("token %q: Authorization %q, want %q", tc.token, got, tc.want)
		}
	}
}
