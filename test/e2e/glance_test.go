package e2e

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The family's start page (apps/glance.yaml): its links, its monitor and its restrictions. The outside feeds are not
// checked here: their sites refuse datacenter addresses now and then (docs/superpowers/specs/2026-12-05-glance-design.md)
var _ = Describe("Glance", Label("sandbox", "glance"), func() {
	// homeContent is Glance's Home page content (the widgets' HTML, which the page itself loads by script)
	homeContent := func(ctx context.Context) (int, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://home."+suiteDomain+"/api/pages/home/content/", nil)
		if err != nil {
			return 0, ""
		}
		resp, err := insecureClient.Do(req)
		if err != nil {
			return 0, ""
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	// monitorSite is the monitor's entry for title: its <li class="monitor-site ..."> up to the next one
	monitorSite := func(body, title string) string {
		for _, site := range strings.Split(body, `<li class="monitor-site`)[1:] {
			if strings.Contains(site, ">"+title+"</a>") {
				return site
			}
		}
		return ""
	}

	It("serves the start page with the generated links", func(ctx SpecContext) {
		Eventually(ctx, func() string {
			code, body := homeContent(ctx)
			if code != http.StatusOK {
				return ""
			}
			return body
		}).WithTimeout(5*time.Minute).WithPolling(10*time.Second).Should(And(
			ContainSubstring("https://argocd."+suiteDomain),
			ContainSubstring("https://auth."+suiteDomain),
			ContainSubstring("https://git."+suiteDomain),
		), "Glance does not serve the generated bookmarks")
	}, SpecTimeout(6*time.Minute))

	It("shows the core's apps up", func(ctx SpecContext) {
		for _, title := range []string{"Kanidm", "Argo CD"} {
			Eventually(ctx, func() string {
				_, body := homeContent(ctx)
				site := monitorSite(body, title)
				if site == "" || strings.Contains(site, "color-negative") {
					return "down or absent: " + site
				}
				return "up"
			}).WithTimeout(5*time.Minute).WithPolling(15*time.Second).Should(Equal("up"), "the monitor does not show %s up", title)
		}
	}, SpecTimeout(11*time.Minute))

	It("runs restricted, with its city", func(ctx SpecContext) {
		// Glance refuses to start when ${secret:location} is missing: Ready means it read the city
		out, err := kube.Kubectl(ctx, "glance", "get", "pods", "-l", "app.kubernetes.io/name=glance", "-o",
			`jsonpath={range .items[*]}{.spec.securityContext.runAsUser} {.status.conditions[?(@.type=="Ready")].status}{"\n"}{end}`)
		Expect(err).NotTo(HaveOccurred(), out)
		Expect(strings.TrimSpace(out)).To(Equal("65534 True"))
		out, err = kube.Kubectl(ctx, "glance", "get", "policyexceptions.policies.kyverno.io", "-o", "name")
		Expect(err).NotTo(HaveOccurred(), out)
		Expect(strings.TrimSpace(out)).To(BeEmpty(), "Glance needs no PolicyException")
	}, SpecTimeout(time.Minute))
})
