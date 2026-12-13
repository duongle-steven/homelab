package offline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every OAuth2 client shows its app's icon in Kanidm's application list, served by platform/kanidm's icon server
// inside the cluster (kaniop never reaches the internet): icons/<the client's host>.png, from lab catalog generate
func TestKanidmClientIcons(t *testing.T) {
	t.Parallel()
	var targets []string
	for _, pattern := range []string{"apps/*.yaml", "platform/*/templates/kanidm-client.yaml", "system/*/templates/kanidm-client.yaml"} {
		paths, err := filepath.Glob(filepath.Join(repo.Root(), pattern))
		require.NoError(t, err)
		for _, path := range paths {
			raw, err := os.ReadFile(path) //#nosec G304 -- a file of the repository
			require.NoError(t, err)
			if !strings.Contains(string(raw), "kind: KanidmOAuth2Client") {
				continue
			}
			rel, _ := filepath.Rel(repo.Root(), path)
			if strings.HasPrefix(rel, "apps/") {
				targets = append(targets, rel)
			} else {
				targets = append(targets, filepath.Dir(filepath.Dir(rel)))
			}
		}
	}
	require.NotEmpty(t, targets)
	for _, target := range targets {
		clients := renderVelero(t, target, "", `select(.kind == "KanidmOAuth2Client") | .spec.origin + " " + (.spec.image.url // "none")`)
		require.NotEmpty(t, strings.TrimSpace(clients), target)
		for _, line := range strings.Split(strings.TrimSpace(clients), "\n") {
			origin, url, _ := strings.Cut(line, " ")
			host := strings.SplitN(strings.TrimPrefix(origin, "https://"), ".", 2)[0]
			assert.Equal(t, "http://kanidm-icons.kanidm.svc.cluster.local/"+host+".png", url, "%s (%s)", target, origin)
			assert.FileExists(t, filepath.Join(repo.Root(), "platform/kanidm/icons", host+".png"), target)
		}
	}
}
