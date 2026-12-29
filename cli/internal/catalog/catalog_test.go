package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// repo writes a minimal repository: files maps a path to its content
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for path, content := range files {
		full := filepath.Join(root, path)
		must(t, os.MkdirAll(filepath.Dir(full), 0o755))
		must(t, os.WriteFile(full, []byte(content), 0o644))
	}
	return root
}

const glance = `controllers: {}
route:
  main:
    hostnames:
      - home.{{ .Values.global.baseDomain }}
configMaps:
  config:
    data:
      glance.yml: |
        pages:
          - name: Home
            columns:
              - size: full
                widgets:
                  - $include: services.yml
          - name: Admin
            columns:
              - size: full
                widgets:
                  - $include: admin.yml
      services.yml: |
        - type: bookmarks
          groups:
            - title: Gone
      admin.yml: |
        - type: bookmarks
          groups:
            - title: Gone too
homelab:
  - route: main
    name: Glance
    description: The family's start page
`

const media = `route:
  main:
    hostnames:
      - media.{{ .Values.global.baseDomain }}
  requests:
    hostnames:
      - requests.{{ .Values.global.baseDomain }}
homelab:
  - route: main
    name: Media
    description: Films and series
    group: Everyday
    icon: jellyfin.svg
  - route: requests
    name: Requests
    description: Ask for a film
    group: Everyday
    icon: jellyseerr.svg
`

const identity = `apiVersion: v2
name: identity
version: 0.0.0
annotations:
  homelab/name: Identity
  homelab/description: Who is who
  homelab/group: Operations
  homelab/icon: kanidm.svg
  homelab/host: auth
`

const mesh = `apiVersion: v2
name: mesh
version: 0.0.0
annotations:
  homelab/name: Mesh
  homelab/description: mTLS between pods
`

// fixture is a small repository; its icons download from a fake (fakeFetch), never the network
func fixture(t *testing.T) string {
	fakeFetch(t)
	return repo(t, map[string]string{
		"apps/glance.yaml":             glance,
		"apps/media.yaml":              media,
		"platform/identity/Chart.yaml": identity,
		"system/mesh/Chart.yaml":       mesh,
	})
}

func TestGenerateFromApps(t *testing.T) {
	files, err := Generate(fixture(t))
	must(t, err)

	apps := string(files["catalog/apps.yaml"])
	// A file's main route takes the file's name, any other route <file>-<route>
	contains(t, apps, "name: media\n")
	contains(t, apps, "name: media-requests\n")
	contains(t, apps, "homelab/host: requests\n")
	contains(t, apps, "argocd/app-name: media\n")
	contains(t, apps, "backstage.io/kubernetes-namespace: media\n")
	contains(t, apps, "owner: group:default/homelab-admins\n")
	contains(t, apps, "system: homelab-apps\n")

	services := servicesBlock(t, files["apps/glance.yaml"])
	contains(t, services, "url: https://media.{{ .Values.global.baseDomain }}")
	contains(t, services, "url: https://requests.{{ .Values.global.baseDomain }}")
	if strings.Contains(services, "Gone") {
		t.Errorf("the hand-written list is replaced")
	}
}

func TestGenerateFromCharts(t *testing.T) {
	files, err := Generate(fixture(t))
	must(t, err)

	contains(t, string(files["catalog/platform.yaml"]), "name: identity\n")
	contains(t, string(files["catalog/system.yaml"]), "name: mesh\n")
	services := servicesBlock(t, files["apps/glance.yaml"]) + blockOf(t, files["apps/glance.yaml"], "admin.yml")
	if strings.Contains(services, "Mesh") {
		t.Errorf("a component without a host or group has no Glance entry")
	}
	// The admin tools' groups go to the page Admin, the household's stay on Home
	if home := servicesBlock(t, files["apps/glance.yaml"]); strings.Contains(home, "title: Operations") {
		t.Errorf("Operations on Home:\n%s", home)
	}
	contains(t, blockOf(t, files["apps/glance.yaml"], "admin.yml"), "url: https://auth.{{ .Values.global.baseDomain }}")
}

func TestGlanceKeepsTheRest(t *testing.T) {
	files, err := Generate(fixture(t))
	must(t, err)
	page := string(files["apps/glance.yaml"])
	contains(t, page, "      glance.yml: |\n        pages:\n")
	contains(t, page, "                  - $include: services.yml\n")
	contains(t, page, "homelab:\n  - route: main\n")
}

type glanceLink struct {
	Title       string `yaml:"title"`
	URL         string `yaml:"url"`
	Description string `yaml:"description"`
	Icon        string `yaml:"icon"`
}

type glanceWidget struct {
	Type   string `yaml:"type"`
	Groups []struct {
		Title string       `yaml:"title"`
		Links []glanceLink `yaml:"links"`
	} `yaml:"groups"`
	Sites []struct {
		glanceLink     `yaml:",inline"`
		AltStatusCodes []int `yaml:"alt-status-codes"`
	} `yaml:"sites"`
}

// glanceServices parses the generated services.yml: the widgets Glance's page includes
func glanceServices(t *testing.T, page []byte) []glanceWidget {
	t.Helper()
	return glanceWidgets(t, page, "services.yml")
}

// glanceWidgets parses one generated file of Glance's ConfigMap (services.yml for Home, admin.yml for Admin)
func glanceWidgets(t *testing.T, page []byte, key string) []glanceWidget {
	t.Helper()
	var app struct {
		ConfigMaps struct {
			Config struct {
				Data map[string]string `yaml:"data"`
			} `yaml:"config"`
		} `yaml:"configMaps"`
	}
	must(t, yaml.Unmarshal(page, &app))
	var widgets []glanceWidget
	must(t, yaml.Unmarshal([]byte(app.ConfigMaps.Config.Data[key]), &widgets))
	return widgets
}

// One bookmarks widget by group in Groups' order, and a monitor with the same sites, each accepting 401 and 403
func TestGlanceServices(t *testing.T) {
	files, err := Generate(fixture(t))
	must(t, err)
	widgets := glanceServices(t, files["apps/glance.yaml"])
	if len(widgets) != 2 || widgets[0].Type != "bookmarks" || widgets[1].Type != "monitor" {
		t.Fatalf("widgets %+v, want bookmarks then monitor", widgets)
	}
	var titles []string
	var links []glanceLink
	for _, g := range widgets[0].Groups {
		titles = append(titles, g.Title)
		links = append(links, g.Links...)
	}
	if strings.Join(titles, ",") != "Everyday" {
		t.Errorf("groups %v, want Everyday", titles)
	}
	want := glanceLink{"Media", "https://media.{{ .Values.global.baseDomain }}", "Films and series", "di:jellyfin.svg"}
	if len(links) != 2 || links[0] != want {
		t.Fatalf("links %+v, want 2 starting with %+v", links, want)
	}
	if len(widgets[1].Sites) != len(links) {
		t.Fatalf("monitor has %d sites, bookmarks %d links", len(widgets[1].Sites), len(links))
	}
	for i, site := range widgets[1].Sites {
		if site.URL != links[i].URL || site.Title != links[i].Title || site.Icon != links[i].Icon {
			t.Errorf("site %d %+v differs from link %+v", i, site.glanceLink, links[i])
		}
		if len(site.AltStatusCodes) != 2 || site.AltStatusCodes[0] != 401 || site.AltStatusCodes[1] != 403 {
			t.Errorf("site %s alt-status-codes %v, want [401 403]", site.Title, site.AltStatusCodes)
		}
	}
}

// An icon given as a URL stays one; a name is a dashboard icon (di:)
func TestGlanceIconURLKept(t *testing.T) {
	root := fixture(t)
	url := "https://auth.{{ .Values.global.baseDomain }}/pkg/img/logo-square.svg"
	must(t, os.WriteFile(filepath.Join(root, "platform/identity/Chart.yaml"),
		[]byte(strings.Replace(identity, "homelab/icon: kanidm.svg", "homelab/icon: "+url, 1)), 0o644))
	files, err := Generate(root)
	must(t, err)
	for _, g := range glanceWidgets(t, files["apps/glance.yaml"], "admin.yml")[0].Groups {
		for _, l := range g.Links {
			if l.Title == "Identity" && l.Icon != url {
				t.Errorf("Identity's icon %q, want %q", l.Icon, url)
			}
		}
	}
}

func TestEveryAppAndComponentDescribed(t *testing.T) {
	root := fixture(t)
	must(t, os.WriteFile(filepath.Join(root, "apps/silent.yaml"), []byte("route: {}\n"), 0o644))
	_, err := Generate(root)
	errorContains(t, err, "apps/silent.yaml")
}

func TestUnknownGroupRefused(t *testing.T) {
	root := fixture(t)
	must(t, os.WriteFile(filepath.Join(root, "system/mesh/Chart.yaml"),
		[]byte(strings.Replace(mesh, "homelab/description: mTLS between pods", "homelab/description: x\n  homelab/group: Misc\n  homelab/icon: x.svg\n  homelab/host: mesh", 1)), 0o644))
	_, err := Generate(root)
	errorContains(t, err, "Misc")
}

func TestCheckReportsDrift(t *testing.T) {
	root := fixture(t)
	must(t, Write(root))
	must(t, Check(root))

	must(t, os.WriteFile(filepath.Join(root, "apps/media.yaml"),
		[]byte(strings.Replace(media, "Films and series", "Films", 1)), 0o644))
	err := Check(root)
	errorContains(t, err, "catalog/apps.yaml")
	errorContains(t, err, "lab catalog generate")
}

// servicesBlock is the services.yml block of a generated Glance app file
func servicesBlock(t *testing.T, page []byte) string {
	t.Helper()
	return blockOf(t, page, "services.yml")
}

// blockOf is one generated block of a Glance app file: from "<key>: |" to the next key at its indent or the end of
// the values
func blockOf(t *testing.T, page []byte, key string) string {
	t.Helper()
	lines := strings.SplitAfter(string(page), "\n")
	var b strings.Builder
	in := false
	for _, line := range lines {
		switch {
		case line == "      "+key+": |\n":
			in = true
		case in && line != "\n" && !strings.HasPrefix(line, "        "):
			return b.String()
		}
		if in {
			b.WriteString(line)
		}
	}
	if !in {
		t.Fatalf("no %s block:\n%s", key, page)
	}
	return b.String()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func contains(t *testing.T, s, want string) {
	t.Helper()
	if !strings.Contains(s, want) {
		t.Errorf("missing %q in:\n%s", want, s)
	}
}

func errorContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v does not name %q", err, want)
	}
}

// A description is free text: Glance's services.yml stays valid YAML whatever it holds
func TestGlanceQuotesText(t *testing.T) {
	root := fixture(t)
	must(t, os.WriteFile(filepath.Join(root, "apps/media.yaml"),
		[]byte(strings.Replace(media, "description: Films and series", `description: "Films: and series # all"`, 1)), 0o644))
	files, err := Generate(root)
	must(t, err)
	if got := glanceServices(t, files["apps/glance.yaml"])[0].Groups[0].Links[0].Description; got != "Films: and series # all" {
		t.Errorf("description %q", got)
	}
}

// A component's TechDocs tab in Backstage opens the homelab's site at the component's own page, or at its first page
func TestDocsTab(t *testing.T) {
	root := fixture(t)
	must(t, os.MkdirAll(filepath.Join(root, "docs/tools"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "docs/tools/auth.md"), nil, 0o644))
	chart := filepath.Join(root, "platform/identity/Chart.yaml")
	must(t, os.WriteFile(chart, []byte(identity+"  homelab/docs: tools/auth\n"), 0o644))
	files, err := Generate(root)
	must(t, err)
	contains(t, string(files["catalog/platform.yaml"]), "backstage.io/techdocs-entity: domain:default/homelab\n")
	contains(t, string(files["catalog/platform.yaml"]), "backstage.io/techdocs-entity-path: /tools/auth/\n")
	contains(t, string(files["catalog/system.yaml"]), "backstage.io/techdocs-entity: domain:default/homelab\n")
	if strings.Contains(string(files["catalog/system.yaml"]), "techdocs-entity-path") {
		t.Error("a component without a page opens the docs' first page")
	}

	must(t, os.WriteFile(chart, []byte(identity+"  homelab/docs: tools/gone\n"), 0o644))
	_, err = Generate(root)
	errorContains(t, err, "docs/tools/gone.md")

	must(t, os.MkdirAll(filepath.Join(root, "docs/superpowers"), 0o755))
	for _, page := range []string{"superpowers/spec", "/tools/auth", "tools/index", "index"} {
		must(t, os.WriteFile(filepath.Join(root, "docs", page+".md"), nil, 0o644))
		must(t, os.WriteFile(chart, []byte(identity+"  homelab/docs: "+page+"\n"), 0o644))
		_, err = Generate(root)
		errorContains(t, err, "is not a page of the site")
	}
}

// The repository's root holds the catalog's entry point: its Domain carries the docs (TechDocs reads mkdocs.yml from the
// entity's own directory), and its Location the generated files
func TestRootEntryPoint(t *testing.T) {
	files, err := Generate(fixture(t))
	must(t, err)
	root := string(files["catalog-info.yaml"])
	contains(t, root, "kind: Domain\n")
	contains(t, root, "backstage.io/techdocs-ref: dir:.\n")
	contains(t, root, "- ./catalog/apps.yaml\n")
	if _, ok := files["catalog/all.yaml"]; ok {
		t.Error("catalog/all.yaml is replaced by catalog-info.yaml")
	}
	if strings.Contains(string(files["catalog/systems.yaml"]), "kind: Domain") {
		t.Error("the Domain moved to catalog-info.yaml")
	}
}

// The groups that own everything and that Backstage's permissions read: configuration, not people (people stay out of
// the catalog; Kanidm's token says who they are)
func TestGroups(t *testing.T) {
	files, err := Generate(fixture(t))
	must(t, err)
	groups := string(files["catalog/groups.yaml"])
	contains(t, groups, "kind: Group\n")
	contains(t, groups, "name: homelab-admins\n")
	contains(t, groups, "name: homelab-editors\n")
	contains(t, string(files["catalog-info.yaml"]), "- ./catalog/groups.yaml\n")
	if strings.Contains(groups, "members:") {
		t.Error("groups name no members: people are not in the catalog")
	}
}

// Glance expands ${...} across its whole config and its services.yml nests text in a block scalar: a Glance entry's
// text holding either is refused rather than written (deferred minors, Glance's final review)
func TestGlanceTextRefused(t *testing.T) {
	for _, bad := range []string{`"Films ${HOME}"`, `"Films\nand series"`} {
		root := fixture(t)
		must(t, os.WriteFile(filepath.Join(root, "apps/media.yaml"),
			[]byte(strings.Replace(media, "description: Films and series", "description: "+bad, 1)), 0o644))
		_, err := Generate(root)
		errorContains(t, err, "Media")
	}
	root := fixture(t)
	must(t, os.WriteFile(filepath.Join(root, "apps/media.yaml"),
		[]byte(strings.Replace(media, "name: Media", `name: "Media ${X}"`, 1)), 0o644))
	_, err := Generate(root)
	errorContains(t, err, "${")
}

// Media apps (a player, its requests and the download managers) share a group on Home, after the everyday ones
func TestGlanceMediaGroup(t *testing.T) {
	root := fixture(t)
	must(t, os.WriteFile(filepath.Join(root, "apps/media.yaml"), []byte(strings.Replace(media, "group: Everyday", "group: Media", 1)), 0o644))
	files, err := Generate(root)
	must(t, err)
	services := servicesBlock(t, files["apps/glance.yaml"])
	everyday, media := strings.Index(services, "title: Everyday\n"), strings.Index(services, "title: Media\n")
	if everyday < 0 || media < everyday {
		t.Errorf("Media missing or before Everyday:\n%s", services)
	}
}

// A long value stays on one line, as yaml v3 wrote it: v4 wraps at 80 columns, which reflowed every generated file
// (catalog/, Glance's services) and would break a scalar written inside a line
func TestLongValuesStayOnOneLine(t *testing.T) {
	long := "The LAN's and the tailnet's DNS: the LAN apps' names, and ads, trackers and malware blocked, " +
		"long enough to pass eighty columns"
	var b strings.Builder
	writeDocs(&b, []map[string]any{{"metadata": map[string]any{"description": long}}})
	if got := strings.Count(strings.TrimSpace(b.String()), "\n"); got != 1 {
		t.Errorf("writeDocs wrapped a long value over %d lines:\n%s", got+1, b.String())
	}
	if got := scalar(long); strings.Contains(got, "\n") {
		t.Errorf("scalar wrapped a long value:\n%s", got)
	}
}
