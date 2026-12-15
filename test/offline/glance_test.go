package offline

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.yaml.in/yaml/v3"

	"github.com/duongle-steven/homelab/test/internal/render"
)

// glanceConfig is a key of Glance's rendered ConfigMap
func glanceConfig(t *testing.T, key string) string {
	t.Helper()
	return render.Yq(t, "apps/glance.yaml", "prod", `select(.kind == "ConfigMap") | .data."`+key+`" // ""`)
}

// Glance's links are generated from each app's and component's description (lab catalog generate): every link
// Homepage held stays (Jellyseerr shows as Seerr, its host unchanged), the household's on the page Home (services.yml)
// and the admin tools' on the page Admin (admin.yml), and each page's monitor watches the same sites
func TestGlanceServicesKept(t *testing.T) {
	pages := map[string][]string{
		"services.yml": {"chat", "jellyfin", "jellyseerr", "paperless", "drive", "transmission", "prowlarr", "radarr",
			"sonarr", "draw", "speedtest", "budget", "drop"},
		"admin.yml": {"auth", "git", "ci", "argocd", "registry", "grafana", "backstage", "kargo", "kiali"},
	}
	for key, hosts := range pages {
		services := glanceConfig(t, key)
		for _, host := range hosts {
			assert.Contains(t, services, "url: https://"+host+".", "Glance's %s lost %s", key, host)
		}
		var widgets []struct {
			Type   string
			Groups []struct{ Links []struct{ URL string } }
			Sites  []struct{ URL string }
		}
		if err := yaml.Unmarshal([]byte(services), &widgets); err != nil || len(widgets) != 2 {
			t.Fatalf("%s: %v, %d widgets:\n%s", key, err, len(widgets), services)
		}
		var links, sites []string
		for _, g := range widgets[0].Groups {
			for _, l := range g.Links {
				links = append(links, l.URL)
			}
		}
		for _, s := range widgets[1].Sites {
			sites = append(sites, s.URL)
		}
		assert.Equal(t, links, sites, "%s: the monitor watches the bookmarks' sites", key)
	}
	assert.Contains(t, glanceConfig(t, "glance.yml"), "- $include: admin.yml", "the page Admin includes admin.yml")
}

// Outside content stays escaped (the spec's anti-goals): extension, html and iframe are never used; custom-api only
// with a template calling no safe* function (html/template escapes the rest) and requests to allowed URLs only
var glanceAllowedAPIs = []string{"https://www.vietcombank.com.vn/api/exchangerates"}

func TestGlanceWidgetsEscapeOutsideContent(t *testing.T) {
	newRequest := regexp.MustCompile(`newRequest\s+"([^"]*)"`)
	for _, key := range []string{"glance.yml", "services.yml"} {
		config := glanceConfig(t, key)
		var doc any
		if err := yaml.Unmarshal([]byte(config), &doc); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		customAPIs := 0
		walkGlanceWidgets(doc, func(w map[string]any) {
			switch w["type"] {
			case "extension", "html", "iframe":
				t.Errorf("%s uses %s", key, w["type"])
			case "custom-api":
				customAPIs++
				template, _ := w["template"].(string)
				assert.NotRegexp(t, `\bsafe(HTML|HTMLAttr|URL|CSS|JS)\b`, template, "%s: a custom-api template calls a safe* function", key)
				urls := []string{}
				if u, ok := w["url"].(string); ok {
					urls = append(urls, u)
				}
				if subs, ok := w["subrequests"].(map[string]any); ok {
					for _, sub := range subs {
						if u, ok := sub.(map[string]any)["url"].(string); ok {
							urls = append(urls, u)
						}
					}
				}
				for _, m := range newRequest.FindAllStringSubmatch(template, -1) {
					urls = append(urls, m[1])
				}
				assert.NotEmpty(t, urls, "%s: a custom-api requests nothing the test can see", key)
				for _, u := range urls {
					assert.Contains(t, glanceAllowedAPIs, u, "%s: custom-api requests %s, which is not allowed", key, u)
				}
			}
		})
		if key == "glance.yml" {
			assert.Equal(t, 1, customAPIs, "the custom-api widgets checked")
		}
	}
}

// walkGlanceWidgets calls f on every map carrying a widget type, nested groups and columns included
func walkGlanceWidgets(node any, f func(map[string]any)) {
	switch n := node.(type) {
	case map[string]any:
		if _, ok := n["type"].(string); ok {
			f(n)
		}
		for _, v := range n {
			walkGlanceWidgets(v, f)
		}
	case []any:
		for _, v := range n {
			walkGlanceWidgets(v, f)
		}
	}
}

// Vietcombank's buying and selling rates replace Yahoo's mid-market USD/VND (the spec's second change)
func TestGlanceVietcombankRates(t *testing.T) {
	config := glanceConfig(t, "glance.yml")
	assert.Contains(t, config, "type: custom-api")
	assert.Contains(t, config, `newRequest "https://www.vietcombank.com.vn/api/exchangerates"`)
	assert.Contains(t, config, `withParameter "date" (now.Format "2006-01-02")`)
	assert.NotContains(t, config, "USDVND=X")
}

// Restricted with no exception: nobody, a read-only root filesystem, no capability, no ServiceAccount token
func TestGlanceRestricted(t *testing.T) {
	assert.Empty(t, strings.TrimSpace(render.Yq(t, "apps/glance.yaml", "prod", `select(.kind == "PolicyException") | .metadata.name`)))
	pod := render.Yq(t, "apps/glance.yaml", "prod", `select(.kind == "Deployment") | .spec.template.spec | [
		.automountServiceAccountToken, .securityContext.runAsUser, .securityContext.runAsNonRoot,
		.containers[0].securityContext.readOnlyRootFilesystem, .containers[0].securityContext.capabilities.drop[0]] | join(" ")`)
	assert.Equal(t, "false 65534 true true ALL", strings.TrimSpace(pod))
}
