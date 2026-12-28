package offline

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A chart's own Issuer syncs a wave before the Certificates it signs: cert-manager's webhook, coming up during a first
// sync, can refuse the Issuer and admit the Certificate a moment later, and Argo CD then waits for that Certificate
// forever without applying the Issuer again (Kargo in v0.14.0-rc.3, 2026-12-28). system/cert-manager is left out: its
// Issuers sync a wave after the webhook itself, once it is healthy (TestCertManagerWaves)
func TestIssuersBeforeTheirCertificates(t *testing.T) {
	root := repo.Root()
	var charts []string
	for _, layer := range []string{"system", "platform"} {
		files, err := filepath.Glob(filepath.Join(root, layer, "*/Chart.yaml"))
		require.NoError(t, err)
		for _, f := range files {
			if chart := layer + "/" + filepath.Base(filepath.Dir(f)); chart != "system/cert-manager" {
				charts = append(charts, chart)
			}
		}
	}
	require.Contains(t, charts, "platform/kargo", "the search for the charts is broken")
	const wave = `(.metadata.annotations["argocd.argoproj.io/sync-wave"] // "0")`
	for _, chart := range charts {
		for _, env := range []string{"prod", "dev"} {
			t.Run(chart+"/"+env, func(t *testing.T) {
				t.Parallel()
				issuers := map[string]int{}
				for _, line := range strings.Split(render.Yq(t, chart, env, `select(.kind == "Issuer") | .metadata.name + " " + `+wave), "\n") {
					if f := strings.Fields(line); len(f) == 2 {
						n, err := strconv.Atoi(f[1])
						require.NoError(t, err, line)
						issuers[f[0]] = n
					}
				}
				var signed int
				for _, line := range strings.Split(render.Yq(t, chart, env, `select(.kind == "Certificate" and .spec.issuerRef.kind == "Issuer") | .metadata.name + " " + .spec.issuerRef.name + " " + `+wave), "\n") {
					f := strings.Fields(line)
					if len(f) != 3 {
						continue
					}
					signed++
					n, err := strconv.Atoi(f[2])
					require.NoError(t, err, line)
					issuer, ok := issuers[f[1]]
					if assert.True(t, ok, "Certificate %s: the chart renders no Issuer %s", f[0], f[1]) {
						assert.Less(t, issuer, n, "Issuer %s does not sync before Certificate %s", f[1], f[0])
					}
				}
				if chart == "platform/kargo" || chart == "system/opentelemetry" {
					assert.Equal(t, 1, signed, "its webhook's Certificate")
				}
			})
		}
	}
}
