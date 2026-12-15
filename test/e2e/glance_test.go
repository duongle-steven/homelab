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
	// pageContent is a Glance page's content (the widgets' HTML, which the page itself loads by script): home, the
	// household's start page, or admin, the admin tools' page (lab catalog generate writes both)
	pageContent := func(ctx context.Context, page string) (int, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://home."+suiteDomain+"/api/pages/"+page+"/content/", nil)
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
		content := func(page string) func() string {
			return func() string {
				code, body := pageContent(ctx, page)
				if code != http.StatusOK {
					return ""
				}
				return body
			}
		}
		Eventually(ctx, content("home")).WithTimeout(5*time.Minute).WithPolling(10*time.Second).Should(And(
			ContainSubstring("https://draw."+suiteDomain),
			Not(ContainSubstring("https://argocd."+suiteDomain)),
		), "the start page does not serve the household's bookmarks, or shows the admin tools")
		Eventually(ctx, content("admin")).WithTimeout(5*time.Minute).WithPolling(10*time.Second).Should(And(
			ContainSubstring("https://argocd."+suiteDomain),
			ContainSubstring("https://auth."+suiteDomain),
			ContainSubstring("https://git."+suiteDomain),
		), "the admin page does not serve the generated admin bookmarks")
	}, SpecTimeout(11*time.Minute))

	// Kanidm and Argo CD are admin tools: their monitor is on the admin page
	It("shows the core's apps up", func(ctx SpecContext) {
		for _, title := range []string{"Kanidm", "Argo CD"} {
			Eventually(ctx, func() string {
				_, body := pageContent(ctx, "admin")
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
