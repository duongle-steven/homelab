package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/duongle-steven/homelab/test/internal/testenv"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// TailnetRouter (docs/superpowers/specs/2026-12-02-tailnet-opentofu-design.md): the router logged in through its link
// is approved and running, tagged tag:homelab-router, and the Gateway's and Blocky's routes are its primary routes, approved by the tailnet's
// policy (infra/_modules/tailscale), not by hand, with its SNAT in place
var _ = Describe("TailnetRouter", Label("production"), func() {
	It("is tagged and routes the Gateway and Blocky", func(ctx context.Context) {
		skipAtPlatformStage(ctx, "tailscale")
		raw, err := os.ReadFile(filepath.Join(repo.Root(), "infra", "production", "cluster", "config.json"))
		Expect(err).NotTo(HaveOccurred())
		var config testenv.Config
		Expect(json.Unmarshal(raw, &config)).To(Succeed())

		out, err := kube.Kubectl(ctx, "tailscale", "exec", "deploy/tailscale", "-c", "app", "--", "tailscale", "status", "--json")
		Expect(err).NotTo(HaveOccurred(), out)
		var status struct {
			// NeedsMachineAuth: the link was opened but the device not approved in the admin console (device approval)
			BackendState string
			Health       []string
			Self         struct {
				Tags          []string
				PrimaryRoutes []string
			}
		}
		Expect(json.Unmarshal([]byte(out), &status)).To(Succeed())
		Expect(status.BackendState).To(Equal("Running"), "approve homelab-router in the admin console (docs/getting-started/vpn-setup.md)")
		Expect(status.Self.Tags).To(ContainElement("tag:homelab-router"))
		Expect(status.Self.PrimaryRoutes).To(ConsistOf(config.ServiceVIPs.Gateway+"/32", config.ServiceVIPs.DNS+"/32"))
		// The subnet routes' SNAT: when tailscale cannot write its firewall rules (it once chose legacy iptables, which the
		// nodes' kernel lacks: TS_DEBUG_FIREWALL_MODE), a device's packets reach the Gateway and its replies never return.
		// tailscale reports it only as a health warning
		Expect(status.Health).NotTo(ContainElement(Or(ContainSubstring("iptables"), ContainSubstring("nftables"))),
			"tailscale's router config failed: kubectl -n tailscale logs deploy/tailscale | grep 'router config'")
	}, SpecTimeout(2*time.Minute))
})
