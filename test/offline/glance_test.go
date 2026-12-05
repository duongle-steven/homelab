package offline

import (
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
// Homepage held stays (Jellyseerr shows as Seerr, its host unchanged), and the monitor watches the same sites
func TestGlanceServicesKept(t *testing.T) {
	services := glanceConfig(t, "services.yml")
	for _, host := range []string{"chat", "jellyfin", "jellyseerr", "paperless", "drive", "transmission", "prowlarr", "radarr",
		"sonarr", "auth", "git", "ci", "argocd", "registry", "grafana", "draw", "speedtest", "backstage", "kargo"} {
		assert.Contains(t, services, "url: https://"+host+".", "Glance lost %s", host)
	}
	var widgets []struct {
		Type   string
		Groups []struct{ Links []struct{ URL string } }
		Sites  []struct{ URL string }
	}
	if err := yaml.Unmarshal([]byte(services), &widgets); err != nil || len(widgets) != 2 {
		t.Fatalf("services.yml: %v, %d widgets:\n%s", err, len(widgets), services)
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
	assert.Equal(t, links, sites, "the monitor watches the bookmarks' sites")
}

// Widgets that put unescaped or remote HTML in the page are never used (the spec's anti-goals)
func TestGlanceNoRawHTMLWidgets(t *testing.T) {
	for _, key := range []string{"glance.yml", "services.yml"} {
		config := glanceConfig(t, key)
		assert.NotEmpty(t, config, key)
		for _, widget := range []string{"extension", "html", "iframe", "custom-api"} {
			assert.NotRegexp(t, `type:\s*["']?`+widget+`["']?\s*$|type:\s*["']?`+widget+`["']?\n`, config, "%s uses %s", key, widget)
		}
	}
}

// Restricted with no exception: nobody, a read-only root filesystem, no capability, no ServiceAccount token
func TestGlanceRestricted(t *testing.T) {
	assert.Empty(t, strings.TrimSpace(render.Yq(t, "apps/glance.yaml", "prod", `select(.kind == "PolicyException") | .metadata.name`)))
	pod := render.Yq(t, "apps/glance.yaml", "prod", `select(.kind == "Deployment") | .spec.template.spec | [
		.automountServiceAccountToken, .securityContext.runAsUser, .securityContext.runAsNonRoot,
		.containers[0].securityContext.readOnlyRootFilesystem, .containers[0].securityContext.capabilities.drop[0]] | join(" ")`)
	assert.Equal(t, "false 65534 true true ALL", strings.TrimSpace(pod))
}
