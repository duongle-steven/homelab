package registry

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fake is a registry that wants an anonymous token, then answers every manifest with status
func fake(t *testing.T, status int) string {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "repository:docker/library/busybox:pull", r.URL.Query().Get("scope"))
		fmt.Fprint(w, `{"token":"anonymous"}`)
	})
	mux.HandleFunc("/v2/docker/library/busybox/manifests/1.37.0", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer anonymous" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+server.URL+`/token",service="fake"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
	})
	return server.URL
}

func TestOfficialTakesTheFirstRegistryThatAnswers(t *testing.T) {
	real := hosts
	t.Cleanup(func() { hosts = real })
	use := func(first, second int) {
		hosts = []struct{ api, prefix string }{
			{fake(t, first), "one.example/docker/library/"}, {fake(t, second), "two.example/docker/library/"},
		}
	}

	use(http.StatusOK, http.StatusOK)
	image, err := Official(t.Context(), "busybox:1.37.0")
	require.NoError(t, err)
	assert.Equal(t, "one.example/docker/library/busybox:1.37.0", image)

	use(http.StatusTooManyRequests, http.StatusOK)
	image, err = Official(t.Context(), "busybox:1.37.0")
	require.NoError(t, err)
	assert.Equal(t, "two.example/docker/library/busybox:1.37.0", image)

	use(http.StatusTooManyRequests, http.StatusTooManyRequests)
	_, err = Official(t.Context(), "busybox:1.37.0")
	assert.ErrorContains(t, err, "429")

	_, err = Official(t.Context(), "busybox")
	assert.ErrorContains(t, err, "no tag")
}
