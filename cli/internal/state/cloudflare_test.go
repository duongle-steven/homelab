package state

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCloudflareCall(t *testing.T) {
	ok := `{"success":true,"result":{"name":"x"}}`
	for _, tc := range []struct {
		name     string
		statuses []int
		body     string
		retries  int
		requests int
		want     string // in the error; empty for success
	}{
		{"success", []int{200}, ok, 3, 1, ""},
		{"a server error is retried", []int{503, 200}, ok, 3, 2, ""},
		{"a rate limit is retried", []int{429, 429, 200}, ok, 3, 3, ""},
		{"a refusal is not", []int{403}, `{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`, 3, 1, "HTTP 403: Authentication error (10000)"},
		{"it gives up", []int{500, 500, 500}, `oops`, 2, 3, "HTTP 500"},
		{"a 200 that is no success", []int{200}, `{"success":false,"errors":[{"code":7,"message":"no"}]}`, 0, 1, "no (7)"},
		{"a 200 that is no JSON", []int{200}, `<html>`, 0, 1, "not JSON"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statuses[min(requests, len(tc.statuses)-1)])
				requests++
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			api := &Cloudflare{Token: "test-token", BaseURL: server.URL, Client: server.Client(), Retries: tc.retries, Backoff: time.Millisecond}
			var result struct{ Name string }
			err := api.call(t.Context(), http.MethodGet, "/x", nil, &result)
			if requests != tc.requests {
				t.Errorf("requests = %d, want %d", requests, tc.requests)
			}
			if tc.want == "" && (err != nil || result.Name != "x") {
				t.Fatalf("result = %+v, %v", result, err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "test-token")) {
				t.Fatalf("error = %v, want %q and no token", err, tc.want)
			}
		})
	}
}
