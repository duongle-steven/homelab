package offline

import (
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/stretchr/testify/assert"
)

// The tailnet's policy grants members only the Gateway's and Blocky's VIPs and their own devices, auto-approves exactly
// the router's two routes, and sets approvals and DNS (infra/_modules/tailscale/tests), against a mock provider
func TestTailnetPolicy(t *testing.T) {
	tofuTest(t, "infra/_modules/tailscale")
}

// The router has no auth key anywhere: it logs in once through the link in its log, tagged, and waits for it
// (docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md). Its routes: TestLANNamesStayPrivate
func TestTailscaleRouterNoKey(t *testing.T) {
	q := func(expr string) string { return render.Yq(t, "apps/tailscale.yaml", "", expr) }
	assert.Empty(t, q(`select(.kind == "ExternalSecret") | .metadata.name`))
	env := func(name string) string {
		return q(`select(.kind == "Deployment") | .spec.template.spec.containers[0].env[] | select(.name == "` + name + `") | .value`)
	}
	names := strings.Split(q(`select(.kind == "Deployment") | .spec.template.spec.containers[0].env[].name`), "\n")
	assert.NotContains(t, names, "TS_AUTHKEY")
	assert.Equal(t, "true", env("TS_AUTH_ONCE"))
	assert.Contains(t, strings.Fields(env("TS_EXTRA_ARGS")), "--advertise-tags=tag:homelab-router")
	assert.Equal(t, "24h", env("TS_BOOT_TIMEOUT"))
}
