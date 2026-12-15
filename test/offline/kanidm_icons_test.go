package offline

import (
	"os"
	"os/exec"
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
			assert.Equal(t, "http://icons.kanidm.svc.cluster.local/"+host+".png", url, "%s (%s)", target, origin)
			assert.FileExists(t, filepath.Join(repo.Root(), "platform/kanidm/icons", host+".png"), target)
		}
	}
}

// Kanidm's PolicyException excuses kaniop's StatefulSet only: the icon server stays under every policy (a broken
// copy of it fails the check)
func TestKanidmIconsUnderPolicy(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("sh", "-c", `scripts/render-chart platform/kanidm | yq "$0"`,
		`(select(.kind == "Deployment" and .metadata.name == "icons") | .spec.template.spec.containers[0].securityContext.allowPrivilegeEscalation) = true`)
	cmd.Dir = repo.Root()
	rendered, err := cmd.Output()
	require.NoError(t, err)
	broken := string(rendered)
	file := filepath.Join(t.TempDir(), "workloads.yaml")
	require.NoError(t, os.WriteFile(file, []byte(broken), 0o644))
	out, err := runCheck(t, "check-policy", repo.Root(), "WORKLOADS="+file)
	assert.Error(t, err, out)
	assert.Contains(t, out, "disallow-privilege-escalation Deployment/kanidm/icons", "a PolicyException excuses the icon server")
}
