package offline

import (
	"os"
	"regexp"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The repository production's bootstrap switches Argo CD to (infra/production/argocd) is the one its read-only token
// reads (platform/forgejo's repository Secret): named in two places, checked equal (14g)
func TestForgejoRepositoryURLAgrees(t *testing.T) {
	hcl, err := os.ReadFile(repo.Root() + "/infra/production/argocd/terragrunt.hcl")
	require.NoError(t, err)
	m := regexp.MustCompile(`(?m)^\s*repository\s*=\s*"([^"]+)"`).FindSubmatch(hcl)
	require.NotNil(t, m, "infra/production/argocd/terragrunt.hcl names no repository")
	secret := render.Yq(t, "platform/forgejo", "", `select(.kind == "ExternalSecret" and .metadata.name == "argocd-repo-forgejo") | .spec.target.template.data.url`)
	assert.Equal(t, string(m[1]), secret)
}
