package offline

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A fresh install's Argo CD renders system/argocd-config before kaniop's, External Secrets' and monitoring's CRDs exist.
// Its templates used to depend on them (.Capabilities): the render came out empty, Argo CD cached it as Synced, and on
// GitHub Actions' fresh sandboxes Argo CD had no Kanidm client and no Forgejo repository for an hour or more (#104).
// Rendered with no --api-versions, every resource is there, each retried by Argo CD until its CRD exists
func TestArgoCDConfigWithoutItsCRDs(t *testing.T) {
	cmd := exec.Command("helm", "template", "argocd-config", "system/argocd-config", "--namespace", "argocd",
		"--set", "global.baseDomain=example.com", "--set", "global.seedRepository=https://example.com/homelab")
	cmd.Dir = repo.Root()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	for _, kind := range []string{"kind: KanidmOAuth2Client", "kind: ExternalSecret", "kind: ServiceMonitor"} {
		assert.Contains(t, string(out), kind)
	}
	// Their CRDs come from system/crds, applied before Argo CD exists: nothing waits for one
	assert.NotContains(t, string(out), "SkipDryRunOnMissingResource")
}

// Argo CD reads our apps' versions from ops/releases with argocd's read-only token (docs/how-to/operate/app-delivery.md)
func TestArgoCDReadsReleases(t *testing.T) {
	// Forgejo's, beside argocd-repo-forgejo: the token exists only where Forgejo runs
	s := renderVelero(t, "platform/forgejo", "", `select(.kind == "ExternalSecret" and .metadata.name == "argocd-repo-releases") | to_yaml`)
	assert.Contains(t, s, "url: http://forgejo-http.forgejo:3000/ops/releases")
	assert.Contains(t, s, "argocd.argoproj.io/secret-type: repository")
	assert.Contains(t, s, "key: argocd/forgejo")
	assert.Equal(t, "argocd", renderVelero(t, "platform/forgejo", "", `select(.kind == "ExternalSecret" and .metadata.name == "argocd-repo-releases") | .metadata.namespace`))
}

// Our apps on the app road sync under AppProject delivered: their release file (ops/releases, which user kargo writes)
// is a whole values overlay, so the project keeps whatever it renders inside their own namespaces and away from every
// cluster-scoped kind but their Namespace (the app delivery review: under default it reached cluster-admin)
func TestDeliveredAppsProject(t *testing.T) {
	project := `select(.kind == "AppProject" and .metadata.name == "delivered")`
	dests := strings.Fields(renderVelero(t, "system/argocd-config", "", project+` | .spec.destinations[] | .namespace`))
	assert.ElementsMatch(t, []string{"blog", "delivery-test", "football-club"}, dests)
	assert.Equal(t, `[{"group":"","kind":"Namespace"}]`, renderVelero(t, "system/argocd-config", "", project+` | .spec.clusterResourceWhitelist | @json`))
	for _, env := range []string{"", "dev"} {
		patch := renderVelero(t, "system/argocd", env, `select(.kind == "ApplicationSet" and .metadata.name == "apps") | .spec.templatePatch`)
		assert.Contains(t, patch, "project: delivered", "env %q", env)
	}
}
