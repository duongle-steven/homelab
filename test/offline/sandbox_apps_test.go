package offline

import (
	"os"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// GitHub Actions' sandboxes deploy every optional app: the release (dev → master) proves paperless and OpenCloud
// before production does, even though the local sandbox runs them only on request
func TestSandboxWorkflowsAllApps(t *testing.T) {
	for _, workflow := range []string{"sandbox-release", "sandbox-retarget", "sandbox", "sandbox-rc"} {
		raw, err := os.ReadFile(repo.Root() + "/.github/workflows/" + workflow + ".yaml")
		require.NoError(t, err)
		assert.True(t, strings.Contains(string(raw), "--apps all"), "%s does not pass --apps all to just dev", workflow)
	}
}
