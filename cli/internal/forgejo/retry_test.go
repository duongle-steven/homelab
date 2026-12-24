package forgejo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// gateway answers each request with the next status and body, then 200, and keeps the bodies it was sent
type gateway struct {
	answers []answer
	bodies  []string
}

type answer struct {
	status int
	body   string
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	g.bodies = append(g.bodies, string(body))
	if n := len(g.bodies); n <= len(g.answers) {
		w.WriteHeader(g.answers[n-1].status)
		_, _ = io.WriteString(w, g.answers[n-1].body)
		return
	}
	_, _ = io.WriteString(w, "ok")
}

func TestRetryUnavailable(t *testing.T) {
	noUpstream := answer{http.StatusServiceUnavailable, "no healthy upstream"}
	for name, c := range map[string]struct {
		method   string
		answers  []answer
		requests int
		status   int
		body     string
	}{
		"a read waits for Forgejo to come back":         {http.MethodGet, []answer{noUpstream, {http.StatusBadGateway, "x"}, {http.StatusGatewayTimeout, "x"}}, 4, 200, "ok"},
		"a write that never reached Forgejo goes again": {http.MethodPost, []answer{noUpstream, noUpstream}, 3, 200, "ok"},
		"a write Forgejo may have seen does not":        {http.MethodPost, []answer{{http.StatusServiceUnavailable, "upstream connect error"}}, 1, 503, "upstream connect error"},
		"nor one the Gateway lost the answer to":        {http.MethodPost, []answer{{http.StatusBadGateway, "no healthy upstream"}}, 1, 502, "no healthy upstream"},
		"another error is the caller's":                 {http.MethodGet, []answer{{http.StatusInternalServerError, "bug"}}, 1, 500, "bug"},
	} {
		t.Run(name, func(t *testing.T) {
			g := &gateway{answers: c.answers}
			server := httptest.NewServer(g)
			defer server.Close()
			client := &http.Client{Transport: retryUnavailable{next: http.DefaultTransport, every: time.Millisecond, limit: time.Minute}}
			req, err := http.NewRequest(c.method, server.URL, strings.NewReader("sent"))
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != c.status || string(body) != c.body || len(g.bodies) != c.requests {
				t.Errorf("got %d %q after %d requests, want %d %q after %d", resp.StatusCode, body, len(g.bodies), c.status, c.body, c.requests)
			}
			for i, sent := range g.bodies {
				if sent != "sent" {
					t.Errorf("request %d carried %q", i+1, sent)
				}
			}
		})
	}
}

func TestRetryUnavailableEnds(t *testing.T) {
	down := make([]answer, 1000)
	for i := range down {
		down[i] = answer{http.StatusServiceUnavailable, "no healthy upstream"}
	}
	server := httptest.NewServer(&gateway{answers: down})
	defer server.Close()

	// Past the limit the caller gets the Gateway's last answer, body included
	client := &http.Client{Transport: retryUnavailable{next: http.DefaultTransport, every: time.Millisecond, limit: 20 * time.Millisecond}}
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || string(body) != "no healthy upstream" {
		t.Errorf("got %d %q", resp.StatusCode, body)
	}

	// The caller's context ends the wait
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	client.Transport = retryUnavailable{next: http.DefaultTransport, every: time.Hour, limit: 2 * time.Hour}
	if resp, err := client.Do(req); !errors.Is(err, context.DeadlineExceeded) {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("want the context's error, got %v", err)
	}
}

func TestEndpointsRetryUnavailable(t *testing.T) {
	if _, ok := ProductionEndpoint("example.org").HTTP.Transport.(retryUnavailable); !ok {
		t.Error("production's client does not retry")
	}
}
