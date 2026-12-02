package offline

import "testing"

// The tailnet's policy grants members only the Gateway's and Blocky's VIPs and their own devices, auto-approves exactly
// the router's two routes, and sets approvals and DNS (infra/_modules/tailscale/tests), against a mock provider
func TestTailnetPolicy(t *testing.T) {
	tofuTest(t, "infra/_modules/tailscale")
}
