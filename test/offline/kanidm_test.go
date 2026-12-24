package offline

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderKanidm renders platform/kanidm for env ("" or dev) and runs a yq expression on it
func renderKanidm(t *testing.T, env, expr string) string {
	t.Helper()
	cmd := exec.Command("bash", "-o", "pipefail", "-c", `scripts/render-chart platform/kanidm $1 | yq -N "$0"`, expr, env)
	cmd.Dir = repo.Root()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	return strings.TrimSpace(string(out))
}

// docs/superpowers/specs/2026-12-02-kanidm-passkey-design.md: every homelab group requires a passkey, in every environment
func TestKanidmGroupsRequirePasskeys(t *testing.T) {
	for _, e := range []string{"", "dev"} {
		t.Run("env="+e, func(t *testing.T) {
			assert.Equal(t,
				"homelab-admins=passkey\nhomelab-editors=passkey\nhomelab-users=passkey\nhomelab-budget=passkey\nhomelab-documents=passkey\nhomelab-files=passkey",
				renderKanidm(t, e, `select(.kind == "KanidmGroup") | .metadata.name + "=" + .spec.accountPolicy.credentialTypeMinimum`))
		})
	}
	// members replaces the whole membership: production's people are added by scripts/onboard-user
	assert.Empty(t, renderKanidm(t, "", `select(.kind == "KanidmGroup" and .spec.members != null) | .metadata.name`))
}
