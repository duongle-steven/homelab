// Package catalog generates Backstage's catalog (catalog/) and Glance's bookmarks and monitor (apps/glance.yaml) from
// the one description each app and component keeps in its own files: a top-level homelab: list in apps/<name>.yaml
// (one item per route), homelab/* annotations in system/*/Chart.yaml and platform/*/Chart.yaml
// (docs/superpowers/specs/2026-11-16-backstage-design.md).
package catalog

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// HomeGroups are the household's bookmark groups on Glance's page Home, AdminGroups the admin tools' on its page
// Admin, each in its page's order; a description naming another group is refused
var (
	HomeGroups  = []string{"Everyday", "Money & papers", "Media", "Tools"}
	AdminGroups = []string{"Operations", "Development"}
	Groups      = append(slices.Clone(HomeGroups), AdminGroups...)
)

const (
	owner      = "group:default/homelab-admins"
	glanceFile = "apps/glance.yaml"
	// Only the Domain homelab has docs, this repository's site: a component's TechDocs tab shows them, opened at its own
	// page
	docsOf     = "backstage.io/techdocs-entity"
	docsEntity = "domain:default/homelab"
)

// entry is one described thing: an app's route or a component
type entry struct {
	Name, Title, Description, Group, Icon, Host, Docs, Namespace, App, System, Type string
}

type appItem struct {
	Route       string `yaml:"route"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Group       string `yaml:"group"`
	Icon        string `yaml:"icon"`
	Docs        string `yaml:"docs"`
}

type appFile struct {
	Route   map[string]struct{ Hostnames []string } `yaml:"route"`
	Homelab []appItem                               `yaml:"homelab"`
}

// readEntries reads and checks every description
func readEntries(root string) ([]entry, error) {
	apps, err := readApps(root)
	if err != nil {
		return nil, err
	}
	var entries []entry
	entries = append(entries, apps...)
	for _, layer := range []string{"platform", "system"} {
		components, err := readCharts(root, layer)
		if err != nil {
			return nil, err
		}
		entries = append(entries, components...)
	}
	for _, e := range entries {
		if e.Docs != "" {
			// The site leaves out docs/superpowers (mkdocs.yml), and an index's address is its directory's
			if strings.HasPrefix(e.Docs, "superpowers/") || path.Clean("/"+e.Docs) != "/"+e.Docs || path.Base(e.Docs) == "index" {
				return nil, fmt.Errorf("%s: docs %q is not a page of the site, as how-to/operate/blog is", e.Name, e.Docs)
			}
			if _, err := os.Stat(filepath.Join(root, "docs", e.Docs+".md")); err != nil {
				return nil, fmt.Errorf("%s: no page docs/%s.md for its docs", e.Name, e.Docs)
			}
		}
		if e.Group != "" && !slices.Contains(Groups, e.Group) {
			return nil, fmt.Errorf("%s: group %q is not one of Glance's (%s)", e.Name, e.Group, strings.Join(Groups, ", "))
		}
		if e.Group != "" && (e.Host == "" || e.Icon == "") {
			return nil, fmt.Errorf("%s: a Glance entry (group %q) needs a host and an icon", e.Name, e.Group)
		}
		// Glance expands ${...} across its whole config, and services.yml nests the text in a block scalar
		for _, text := range []string{e.Title, e.Description} {
			if e.Group != "" && (strings.Contains(text, "${") || strings.Contains(text, "\n")) {
				return nil, fmt.Errorf("%s: a Glance entry's name and description hold no ${ and no newline: %q", e.Title, text)
			}
		}
	}

	return entries, nil
}

// Generate returns every generated text file by its path under root (the icons are Write's: they need the network)
func Generate(root string) (map[string][]byte, error) {
	entries, err := readEntries(root)
	if err != nil {
		return nil, err
	}

	files := map[string][]byte{"catalog-info.yaml": entryPoint()}
	for _, system := range []struct{ file, name string }{{"apps", "homelab-apps"}, {"platform", "homelab-platform"}, {"system", "homelab-system"}} {
		var mine []entry
		for _, e := range entries {
			if e.System == system.name {
				mine = append(mine, e)
			}
		}
		files["catalog/"+system.file+".yaml"] = components(mine)
	}
	files["catalog/systems.yaml"] = systems()
	files["catalog/groups.yaml"] = groups()

	page, err := os.ReadFile(filepath.Join(root, glanceFile))
	if err != nil {
		return nil, err
	}
	page, err = replaceKey(page, "services.yml", services(entries, HomeGroups))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", glanceFile, err)
	}
	page, err = replaceKey(page, "admin.yml", services(entries, AdminGroups))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", glanceFile, err)
	}
	files[glanceFile] = page
	return files, nil
}

// Write generates and writes every file
func Write(root string) error {
	files, err := Generate(root)
	if err != nil {
		return err
	}
	if err := writeIcons(root); err != nil {
		return err
	}
	for path, content := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil { //#nosec G301 -- a repository directory for generated catalog files, world-readable like the rest of the tree
			return err
		}
		if err := os.WriteFile(full, content, 0o644); err != nil { //#nosec G306 -- generated catalog and Glance files are public data committed to git, not a secret
			return err
		}
	}
	return nil
}

// Check fails when a generated file differs from the one on disk
func Check(root string) error {
	files, err := Generate(root)
	if err != nil {
		return err
	}
	var stale []string
	for path, content := range files {
		have, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || !bytes.Equal(have, content) {
			stale = append(stale, path)
		}
	}
	icons, err := staleIcons(root)
	if err != nil {
		return err
	}
	stale = append(stale, icons...)
	if len(stale) == 0 {
		return nil
	}
	slices.Sort(stale)
	return fmt.Errorf("out of date (run lab catalog generate): %s", strings.Join(stale, ", "))
}

func readApps(root string) ([]entry, error) {
	paths, err := filepath.Glob(filepath.Join(root, "apps", "*.yaml"))
	if err != nil {
		return nil, err
	}
	slices.Sort(paths)
	var entries []entry
	for _, path := range paths {
		rel, _ := filepath.Rel(root, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var f appFile
		if err := yaml.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		if len(f.Homelab) == 0 {
			return nil, fmt.Errorf("%s: no homelab: description", rel)
		}
		app := strings.TrimSuffix(filepath.Base(path), ".yaml")
		for _, item := range f.Homelab {
			if item.Name == "" || item.Description == "" {
				return nil, fmt.Errorf("%s: an item without a name or description", rel)
			}
			name := app
			if item.Route != "" && item.Route != "main" {
				name = app + "-" + item.Route
			}
			host := ""
			if item.Route != "" {
				route, ok := f.Route[item.Route]
				if !ok || len(route.Hostnames) == 0 {
					return nil, fmt.Errorf("%s: route %q has no hostnames", rel, item.Route)
				}
				host, _, _ = strings.Cut(route.Hostnames[0], ".")
			}
			entries = append(entries, entry{Name: name, Title: item.Name, Description: item.Description, Group: item.Group,
				Icon: item.Icon, Host: host, Docs: item.Docs, Namespace: app, App: app, System: "homelab-apps", Type: "service"})
		}
	}
	return entries, nil
}

func readCharts(root, layer string) ([]entry, error) {
	paths, err := filepath.Glob(filepath.Join(root, layer, "*", "Chart.yaml"))
	if err != nil {
		return nil, err
	}
	slices.Sort(paths)
	var entries []entry
	for _, path := range paths {
		rel, _ := filepath.Rel(root, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var chart struct{ Annotations map[string]string }
		if err := yaml.Unmarshal(data, &chart); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		a := chart.Annotations
		if a["homelab/name"] == "" || a["homelab/description"] == "" {
			return nil, fmt.Errorf("%s: no homelab/name or homelab/description annotation", rel)
		}
		dir := filepath.Base(filepath.Dir(path))
		entries = append(entries, entry{Name: dir, Title: a["homelab/name"], Description: a["homelab/description"],
			Group: a["homelab/group"], Icon: a["homelab/icon"], Host: a["homelab/host"], Docs: a["homelab/docs"], Namespace: dir, App: dir,
			System: "homelab-" + layer, Type: "platform"})
	}
	return entries, nil
}

const header = "# Generated by lab catalog generate from each app's and component's description: do not edit\n"

// entryPoint is the repository's catalog-info.yaml: the Domain homelab, whose docs are this repository's MkDocs site
// (TechDocs builds mkdocs.yml from the entity's own directory), and the Location of the generated files
func entryPoint() []byte {
	var b strings.Builder
	b.WriteString(header)
	writeDocs(&b, []map[string]any{{
		"apiVersion": "backstage.io/v1alpha1", "kind": "Domain",
		"metadata": map[string]any{"name": "homelab", "description": "The homelab",
			"annotations": map[string]any{"backstage.io/techdocs-ref": "dir:."}},
		"spec": map[string]any{"owner": owner},
	}, {
		"apiVersion": "backstage.io/v1alpha1", "kind": "Location",
		"metadata": map[string]any{"name": "homelab"},
		"spec": map[string]any{"targets": []string{"./catalog/groups.yaml", "./catalog/systems.yaml", "./catalog/apps.yaml",
			"./catalog/platform.yaml", "./catalog/system.yaml"}},
	}})
	return []byte(b.String())
}

func systems() []byte {
	var b strings.Builder
	b.WriteString(header)
	var docs []map[string]any
	for _, s := range []struct{ name, description string }{
		{"homelab-apps", "The apps people use (apps/)"},
		{"homelab-platform", "What the apps build on: identity, git, CI, secrets, data (platform/)"},
		{"homelab-system", "The cluster's own services: networking, policy, observability, backups (system/)"},
	} {
		docs = append(docs, map[string]any{
			"apiVersion": "backstage.io/v1alpha1", "kind": "System",
			"metadata": map[string]any{"name": s.name, "description": s.description, "annotations": map[string]any{docsOf: docsEntity}},
			"spec":     map[string]any{"owner": owner, "domain": "homelab"},
		})
	}
	writeDocs(&b, docs)
	return []byte(b.String())
}

// groups are Kanidm's homelab-admins and homelab-editors, which own everything and which Backstage's permissions read
// from the sign-in token; no members: people stay out of the catalog
func groups() []byte {
	var b strings.Builder
	b.WriteString(header)
	var docs []map[string]any
	for _, g := range []struct{ name, description string }{
		{"homelab-admins", "Run the homelab: everything, templates included (Kanidm group)"},
		{"homelab-editors", "Look after the apps: read and refresh, no templates (Kanidm group)"},
	} {
		docs = append(docs, map[string]any{
			"apiVersion": "backstage.io/v1alpha1", "kind": "Group",
			"metadata": map[string]any{"name": g.name, "description": g.description},
			"spec":     map[string]any{"type": "team", "children": []string{}},
		})
	}
	writeDocs(&b, docs)
	return []byte(b.String())
}

func components(entries []entry) []byte {
	var b strings.Builder
	b.WriteString(header)
	var docs []map[string]any
	for _, e := range entries {
		annotations := map[string]any{
			"argocd/app-name":                        e.App,
			"backstage.io/kubernetes-namespace":      e.Namespace,
			"backstage.io/kubernetes-label-selector": "app.kubernetes.io/instance=" + e.App,
		}
		annotations[docsOf] = docsEntity
		if e.Docs != "" {
			annotations["backstage.io/techdocs-entity-path"] = "/" + e.Docs + "/"
		}
		if e.Host != "" {
			// The host's first label: Backstage adds the environment's domain (no domain in git)
			annotations["homelab/host"] = e.Host
		}
		docs = append(docs, map[string]any{
			"apiVersion": "backstage.io/v1alpha1", "kind": "Component",
			"metadata": map[string]any{"name": e.Name, "title": e.Title, "description": e.Description, "annotations": annotations},
			"spec":     map[string]any{"type": e.Type, "lifecycle": "production", "owner": owner, "system": e.System},
		})
	}
	writeDocs(&b, docs)
	return []byte(b.String())
}

func writeDocs(b *strings.Builder, docs []map[string]any) {
	for i, doc := range docs {
		if i > 0 {
			b.WriteString("---\n")
		}
		// yaml v3's output: v4's dumper wraps at 80 columns unless told not to, which would reflow every generated file
		var out bytes.Buffer
		dumper, err := yaml.NewDumper(&out, yaml.WithV3Defaults(), yaml.WithIndent(2), yaml.WithLineWidth(-1))
		if err != nil {
			panic(err) // only an invalid option fails, and these are fixed
		}
		if err := dumper.Dump(doc); err != nil {
			panic(err) // a map of strings, lists and maps always dumps
		}
		if err := dumper.Close(); err != nil {
			panic(err)
		}
		b.Write(out.Bytes())
	}
}

// services is a file Glance's page includes (services.yml for Home, admin.yml for Admin): a bookmarks widget with the
// described hosts of groups, in their order, each group by name, and a monitor of the same sites (401 and 403 count as up: an app behind Kanidm,
// or an API refusing anonymous callers, still answers)
func services(entries []entry, order []string) string {
	var groups [][]entry
	var titles []string
	for _, group := range order {
		var mine []entry
		for _, e := range entries {
			if e.Group == group {
				mine = append(mine, e)
			}
		}
		if len(mine) == 0 {
			continue
		}
		slices.SortFunc(mine, func(a, b entry) int { return strings.Compare(a.Title, b.Title) })
		groups = append(groups, mine)
		titles = append(titles, group)
	}
	link := func(b *strings.Builder, indent string, e entry) {
		fmt.Fprintf(b, "%s- title: %s\n%s  url: https://%s.{{ .Values.global.baseDomain }}\n%s  icon: %s\n", indent,
			scalar(e.Title), indent, e.Host, indent, scalar(icon(e.Icon)))
	}
	var b strings.Builder
	b.WriteString("# Generated by lab catalog generate from each app's and component's description: do not edit\n")
	b.WriteString("- type: bookmarks\n  title: Services\n  groups:\n")
	for i, mine := range groups {
		fmt.Fprintf(&b, "    - title: %s\n      links:\n", scalar(titles[i]))
		for _, e := range mine {
			link(&b, "        ", e)
			fmt.Fprintf(&b, "          description: %s\n", scalar(e.Description))
		}
	}
	b.WriteString("- type: monitor\n  title: Status\n  cache: 1m\n  sites:\n")
	for _, mine := range groups {
		for _, e := range mine {
			link(&b, "    ", e)
			b.WriteString("      alt-status-codes: [401, 403]\n")
		}
	}
	return b.String()
}

// icon is a description's icon for Glance: a URL as it is, a name from dashboard-icons (di:)
func icon(s string) string {
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return s
	}
	return "di:" + s
}

// replaceKey replaces the block scalar key of Glance's app file (key: |), keeping every other line
func replaceKey(page []byte, key, content string) ([]byte, error) {
	lines := strings.SplitAfter(string(page), "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == key+": |" {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("no %s: | block", key)
	}
	keyIndent := len(lines[start]) - len(strings.TrimLeft(lines[start], " "))
	end := start + 1
	for end < len(lines) {
		line := lines[end]
		if strings.TrimSpace(line) != "" && len(line)-len(strings.TrimLeft(line, " ")) <= keyIndent {
			break
		}
		end++
	}
	indent := strings.Repeat(" ", keyIndent+2)
	var block strings.Builder
	for _, line := range strings.SplitAfter(strings.TrimSuffix(content, "\n"), "\n") {
		block.WriteString(indent + strings.TrimSuffix(line, "\n") + "\n")
	}
	out := strings.Join(lines[:start+1], "") + block.String() + strings.Join(lines[end:], "")
	return []byte(out), nil
}

// scalar is s as a YAML scalar, quoted only when it must be
func scalar(s string) string {
	out, _ := yaml.Marshal(s)
	return strings.TrimSuffix(string(out), "\n")
}
