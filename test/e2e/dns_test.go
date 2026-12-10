package e2e

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// blockyResolver asks Blocky on the node's port 53 (ServiceLB in the sandbox) over network, udp or tcp, and nothing
// else: no fallback to the workstation's resolver
func blockyResolver(network string) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, net.JoinHostPort(gatewayAddress(), "53"))
		},
	}
}

func lookup(ctx context.Context, network, name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return blockyResolver(network).LookupHost(ctx, name)
}

// LAN DNS (docs/superpowers/specs/2026-11-28-lan-dns-design.md): Blocky answers the LAN apps' names itself (the sandbox
// maps them to 127.0.0.2, where *.127-0-0-1.nip.io would answer 127.0.0.1), sends every other name upstream over DoT,
// blocks its denylist and lets its allowlist through
var _ = Describe("DNS", Label("sandbox", "dns"), func() {
	It("answers the LAN apps' names, filters, and is scraped", func(ctx SpecContext) {
		waitForDeployment(ctx, "blocky", "blocky")
		for _, network := range []string{"udp", "tcp"} {
			By("over " + network)
			Eventually(ctx, func() ([]string, error) {
				return lookup(ctx, network, "git."+suiteDomain)
			}).WithTimeout(3*time.Minute).WithPolling(10*time.Second).Should(Equal([]string{"127.0.0.2"}), "a LAN app's name is Blocky's")

			// A public app's name is not mapped: the upstream answers it (nip.io's wildcard)
			Expect(lookup(ctx, network, "www."+suiteDomain)).To(Equal([]string{"127.0.0.1"}))
			public, err := lookup(ctx, network, "example.com")
			Expect(err).NotTo(HaveOccurred())
			Expect(public).NotTo(BeEmpty())

			Eventually(ctx, func() ([]string, error) {
				return lookup(ctx, network, "blocked.homelab.test")
			}).WithTimeout(3*time.Minute).WithPolling(10*time.Second).Should(ContainElement("0.0.0.0"), "the denylist blocks")
			Expect(lookup(ctx, network, "ads.blocked.homelab.test")).To(ContainElement("0.0.0.0"), "a wildcard entry blocks subdomains")

			// The allowlist wins over the denylist: the name goes upstream, where homelab.test does not exist
			allowed, err := lookup(ctx, network, "allowed.blocked.homelab.test")
			var dnsErr *net.DNSError
			if err != nil {
				Expect(errors.As(err, &dnsErr) && dnsErr.IsNotFound).To(BeTrue(), "%v", err)
			}
			Expect(allowed).NotTo(ContainElement("0.0.0.0"))
		}

		Eventually(ctx, func() int {
			metrics, err := prometheusQuery(ctx, `up{job="blocky",namespace="blocky"} == 1`)
			if err != nil {
				return 0
			}
			return len(metrics)
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(Equal(1), "Prometheus scrapes Blocky")
		Eventually(ctx, func() bool {
			rules, err := kube.Kubectl(ctx, "monitoring-system", "get", "--raw",
				"/api/v1/namespaces/monitoring-system/services/monitoring-system-kube-pro-prometheus:9090/proxy/api/v1/rules?type=alert")
			return err == nil && strings.Contains(rules, `"BlockyDown"`) && strings.Contains(rules, `"BlockyDegraded"`) &&
				strings.Contains(rules, `"BlockyBlocklistEmpty"`)
		}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(BeTrue(), "Blocky's alerts are loaded")
		firing, err := prometheusQuery(ctx, `ALERTS{alertname=~"Blocky.*",alertstate="firing"}`)
		Expect(err).NotTo(HaveOccurred())
		Expect(firing).To(BeEmpty(), "no Blocky alert fires")
	}, SpecTimeout(15*time.Minute))
})
