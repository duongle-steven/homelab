package docsgen

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// valuesDir holds a page per component and app, and their index
const valuesDir = Dir + "/values"

// bootstrapped are the components no ApplicationSet deploys: infra/_modules/argocd applies them everywhere
var bootstrapped = []string{"system/argocd", "system/crds"}

// valueEnvs are the environments' columns, and the files each loads over values.yaml, as scripts/render-chart does
var valueEnvs = []struct {
	name, shown string
	over        []string
}{
	{"prod", "Production", nil},
	{"dev", "Sandbox", []string{"values-local.yaml", "values-dev.yaml"}},
	{"testbed", "Testbed", []string{"values-local.yaml", "values-testbed.yaml"}},
}

// valueFile is one values file of a component, read once
type valueFile struct {
	rel     string
	tree    *yaml.Node
	entries map[string]entry
	order   []string
}

// envValues is what one environment gets: its files in order and their merge
type envValues struct {
	shown string
	files []*valueFile
	tree  *yaml.Node
}

// about is what a page says of its component before the tables
type about struct{ Name, Description, Docs string }

// Values writes docs/reference/generated/values/: for each chart of system/ and platform/ and each app, every value its
// files set, the pinned chart's default, each environment's value and the comment that says why
// (docs/superpowers/specs/2027-01-02-values-reference-design.md)
func Values(root string) ([]Page, error) {
	repository, err := seedRepository(root)
	if err != nil {
		return nil, err
	}
	deploys := map[string]func(string) bool{}
	for _, e := range valueEnvs {
		if deploys[e.name], err = deployed(root, e.name); err != nil {
			return nil, err
		}
	}
	var index strings.Builder
	index.WriteString(Header + "# Values\n\nEvery value this repository sets, chart by chart: the chart's own default, what each environment gets and why. " +
		"[How to explain a value](../../../how-to/extend/write-the-docs.md#generated-pages) says which ones need a reason. " +
		"The apps are a catalogue: a page here does not say which apps a homelab runs.\n")
	var pages []Page
	for _, layer := range []struct{ title, glob string }{
		{"System", "system/*/Chart.yaml"}, {"Platform", "platform/*/Chart.yaml"}, {"Apps", "apps/*.yaml"},
	} {
		found, err := filepath.Glob(filepath.Join(root, layer.glob))
		if err != nil {
			return nil, err
		}
		var rows [][]string
		for _, path := range found {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil, err
			}
			c := component{root: root, repository: repository, target: filepath.ToSlash(rel), name: "app-" + strings.TrimSuffix(filepath.Base(rel), ".yaml"), app: true}
			if layer.title != "Apps" {
				c.target = filepath.ToSlash(filepath.Dir(rel))
				c.name, c.app = filepath.Base(c.target), false
			}
			info, page, err := c.page(deploys)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", c.target, err)
			}
			if page == "" {
				rows = append(rows, []string{inert(info.Name), inert(info.Description) + " (sets no value)"})
				continue
			}
			pages = append(pages, Page{Path: valuesDir + "/" + c.name + ".md", Content: []byte(page)})
			rows = append(rows, []string{"[" + inert(info.Name) + "](" + c.name + ".md)", inert(info.Description)})
		}
		if len(rows) > 0 {
			index.WriteString("\n## " + layer.title + "\n\n" + table([]string{"Values of", "What it is"}, rows))
		}
	}
	return append(pages, Page{Path: valuesDir + "/index.md", Content: []byte(index.String())}), nil
}

type component struct {
	root, repository string
	target           string // system/blocky, apps/ntfy.yaml
	name             string // its page's
	app              bool
}

func (c component) page(deploys map[string]func(string) bool) (about, string, error) {
	info, err := c.about()
	if err != nil {
		return info, "", err
	}
	files, err := c.files()
	if err != nil {
		return info, "", err
	}
	envs, err := c.envs(files, deploys)
	if err != nil {
		return info, "", err
	}
	var paths []string
	for _, e := range envs {
		for _, f := range e.files {
			for _, p := range f.order {
				if !slices.Contains(paths, p) && !versionKey(p) {
					paths = append(paths, p)
				}
			}
		}
	}
	if len(paths) == 0 {
		return info, "", nil
	}
	envs = dropSameTestbed(envs, paths)
	defaults, sources, err := chartDefaults(c.root, c.target)
	if err != nil {
		return info, "", err
	}

	var b strings.Builder
	b.WriteString(Header + "# " + inert(info.Name) + "\n\n" + inert(info.Description) + ".")
	if info.Docs != "" {
		b.WriteString(" See [its guide](../../../" + info.Docs + ".md).")
	}
	b.WriteString("\n\n")
	if len(sources) > 0 {
		var charts []string
		for _, s := range sources {
			charts = append(charts, s.Name+" "+s.Version+" ([all its values]("+upstreamLink(s)+"))")
		}
		b.WriteString("Chart: " + strings.Join(charts, ", ") + ". Below is what this\nrepository sets; the rest is the chart's default. ")
	} else {
		b.WriteString("A chart of our own, with no other chart under it. ")
	}
	b.WriteString("Files: " + c.fileList(envs) + ".\n")

	header := []string{"Value"}
	if len(sources) > 0 {
		header = append(header, "Chart's default")
	}
	for _, e := range envs {
		header = append(header, e.shown)
	}
	header = append(header, "Why")
	for _, block := range blocks(paths, sources, c.app) {
		var rows [][]string
		for _, p := range block.paths {
			row := []string{code(p)}
			if len(sources) > 0 {
				cell := "not in the chart"
				if n, ok := defaultOf(defaults, p); ok {
					cell = showValue(n, "")
				}
				row = append(row, cell)
			}
			for i, e := range envs {
				cell := c.cell(e, p)
				if i > 0 && envs[0].shown == "Production" && e.same(envs[0], p) {
					cell = "same"
				}
				row = append(row, cell)
			}
			rows = append(rows, append(row, why(envs, p)))
		}
		b.WriteString("\n## " + block.title + "\n\n" + table(header, rows))
	}
	return info, b.String(), nil
}

// about reads the component's description, where lab catalog generate does
func (c component) about() (about, error) {
	var file struct {
		Annotations map[string]string `yaml:"annotations"`
		Homelab     []about           `yaml:"homelab"`
	}
	path := c.target
	if !c.app {
		path += "/Chart.yaml"
	}
	raw, err := os.ReadFile(filepath.Join(c.root, path))
	if err != nil {
		return about{}, err
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		return about{}, err
	}
	info := about{file.Annotations["homelab/name"], file.Annotations["homelab/description"], file.Annotations["homelab/docs"]}
	if c.app && len(file.Homelab) > 0 {
		info = file.Homelab[0]
	}
	if info.Name == "" || info.Description == "" {
		return info, fmt.Errorf("no name or description (docs/how-to/extend/add-a-component.md)")
	}
	return info, nil
}

// files reads the component's values files, by their base name; an app's only file is its values.yaml
func (c component) files() (map[string]*valueFile, error) {
	paths := map[string]string{"values.yaml": c.target}
	if !c.app {
		for _, name := range []string{"values.yaml", "values-local.yaml", "values-dev.yaml", "values-testbed.yaml"} {
			paths[name] = c.target + "/" + name
		}
	}
	out := map[string]*valueFile{}
	for name, rel := range paths {
		raw, err := os.ReadFile(filepath.Join(c.root, rel))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		f := &valueFile{rel: rel, entries: map[string]entry{}}
		if f.tree, err = mapping(raw); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		entries, err := readValues(filepath.Join(c.root, rel))
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			f.entries[e.Path] = e
			f.order = append(f.order, e.Path)
		}
		out[name] = f
	}
	return out, nil
}

// envs are the environments that deploy the component, each with its files merged. An app has one file and one column
func (c component) envs(files map[string]*valueFile, deploys map[string]func(string) bool) ([]envValues, error) {
	var out []envValues
	for _, e := range valueEnvs {
		if c.app && e.name != "prod" || !c.app && !slices.Contains(bootstrapped, c.target) && !deploys[e.name](c.target) {
			continue
		}
		v := envValues{shown: e.shown, tree: &yaml.Node{Kind: yaml.MappingNode}}
		if c.app {
			v.shown = "Value set"
		}
		for _, name := range append([]string{"values.yaml"}, e.over...) {
			if f := files[name]; f != nil {
				v.files = append(v.files, f)
				v.tree = overlay(v.tree, f.tree, false)
			}
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no environment deploys it (system/argocd/values*.yaml)")
	}
	return out, nil
}

// same reports whether both environments set the same value at path
func (e envValues) same(other envValues, path string) bool {
	a, inA := defaultOf(e.tree, path)
	b, inB := defaultOf(other.tree, path)
	return inA && inB && nodeText(a) == nodeText(b)
}

// nodeText tells two values apart, whatever their comments and style
func nodeText(n *yaml.Node) string {
	var b strings.Builder
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		n = resolved(n)
		fmt.Fprintf(&b, "%d%q(", n.Kind, n.Value)
		for _, c := range n.Content {
			walk(c)
		}
		b.WriteString(")")
	}
	walk(n)
	return b.String()
}

// dropSameTestbed drops the testbed's column where it would only repeat production's
func dropSameTestbed(envs []envValues, paths []string) []envValues {
	last := envs[len(envs)-1]
	if last.shown != "Testbed" || envs[0].shown != "Production" {
		return envs
	}
	for _, p := range paths {
		_, set := defaultOf(last.tree, p)
		_, prod := defaultOf(envs[0].tree, p)
		if (set || prod) && !last.same(envs[0], p) {
			return envs
		}
	}
	return envs[:len(envs)-1]
}

func (c component) fileList(envs []envValues) string {
	var rels []string
	for _, e := range envs {
		for _, f := range e.files {
			if !slices.Contains(rels, "`"+f.rel+"`") {
				rels = append(rels, "`"+f.rel+"`")
			}
		}
	}
	list := strings.Join(rels, ", ")
	if seed := c.target + "/values-seed.yaml"; !c.app && exists(filepath.Join(c.root, seed)) {
		list += "; `" + seed + "` is the first install's and is not shown"
	}
	return list
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// cell shows what e sets at path, a summary linked to the line that set it last
func (c component) cell(e envValues, path string) string {
	n, ok := defaultOf(e.tree, path)
	if !ok {
		return "not set"
	}
	if n.Kind == yaml.MappingNode && len(n.Content) > 0 {
		parent, _, _ := strings.Cut(path, ".")
		if parent != "rawResources" {
			return "below" // an empty map another file fills: its values have their own rows
		}
	}
	link := ""
	for _, f := range e.files {
		if at, ok := f.entries[path]; ok {
			link = fmt.Sprintf("%s/blob/master/%s#L%d", c.repository, f.rel, at.Line)
		}
	}
	return showValue(n, link)
}

// block is one table: the values below one key
type block struct {
	title string
	paths []string
}

// blocks groups the paths by their first key, or the first below a subchart's own, which would hold the whole page
func blocks(paths []string, sources []source, app bool) []block {
	var out []block
	for _, p := range paths {
		keys := splitPath(p)
		depth := 1
		if !app && slices.ContainsFunc(sources, func(s source) bool { return s.Name == keys[0] }) {
			depth = 2
		}
		title := ""
		switch {
		case len(keys) > depth:
			title = "`" + join(keys[:depth]) + "`"
		case len(keys) > 1:
			title = "`" + join(keys[:len(keys)-1]) + "`"
		case app:
			title = "Top level"
		default:
			title = "The chart's own values"
		}
		i := slices.IndexFunc(out, func(b block) bool { return b.title == title })
		if i < 0 {
			i, out = len(out), append(out, block{title: title})
		}
		out[i].paths = append(out[i].paths, p)
	}
	return out
}

func join(keys []string) string {
	path := ""
	for _, k := range keys {
		path = joinPath(path, k)
	}
	return path
}

// why gathers the reasons at path: values.yaml's, then each overlay's with the environments that load it
func why(envs []envValues, path string) string {
	type reason struct{ text, envs string }
	var reasons []reason
	seen := map[*valueFile]bool{}
	for _, e := range envs {
		for _, f := range e.files {
			at, ok := f.entries[path]
			if !ok || seen[f] {
				continue
			}
			seen[f] = true
			var loads []string
			for _, other := range envs {
				if slices.Contains(other.files, f) {
					loads = append(loads, other.shown)
				}
			}
			text := braces.Replace(inert(at.Reason))
			if text == "" {
				switch classify(at) {
				case standard:
					text = "[the house's standard](../../../how-to/operate/policy.md)"
				case choice:
					text = notExplained
				}
			}
			if text == "" {
				continue
			}
			prefix := ""
			if base := filepath.Base(f.rel); strings.HasPrefix(base, "values-") {
				prefix = strings.Join(loads, " and ") + ": "
				prefix = prefix[:1] + strings.ToLower(prefix[1:])
			}
			reasons = append(reasons, reason{text, prefix})
		}
	}
	var out []string
	for _, r := range reasons {
		out = append(out, r.envs+strings.TrimSuffix(r.text, "."))
	}
	return strings.Join(out, ". ")
}

// braces keep a reason ending in {...} whole: Markdown's attr_list (mkdocs.yml) would take it for HTML attributes
var braces = strings.NewReplacer("{", "&#123;", "}", "&#125;")

const notExplained = "not explained yet"

func code(s string) string { return "<code>" + inert(s) + "</code>" }

// shownItems is how long a list of plain items may be to be shown whole
const shownItems = 5

// showValue writes a value as a table's cell; a long list, a list of maps, a text and a resource become a summary
func showValue(n *yaml.Node, link string) string {
	n = resolved(n)
	summary := ""
	switch n.Kind {
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			return code("[]")
		}
		items := make([]string, 0, len(n.Content))
		for _, item := range n.Content {
			item = resolved(item)
			if item.Kind == yaml.ScalarNode && !strings.Contains(strings.TrimSpace(item.Value), "\n") {
				items = append(items, showValue(item, ""))
			}
		}
		if len(items) == len(n.Content) && len(items) <= shownItems {
			return strings.Join(items, ", ")
		}
		summary = count(len(n.Content), "entry", "entries")
	case yaml.MappingNode:
		if len(n.Content) == 0 {
			return code("{}")
		}
		summary = count(len(pairsOf(n)), "key", "keys")
		if kind := scalar(field(n, "kind")); kind != "" {
			summary = "a " + inert(kind)
		}
	default:
		text := strings.TrimSpace(n.Value)
		switch {
		case n.Tag == "!!null":
			return code("null")
		case text == "":
			return "empty"
		case !strings.Contains(text, "\n"):
			return code(withoutVersion(text))
		}
		summary = "text, " + count(strings.Count(text, "\n")+1, "line", "lines")
	}
	if link == "" {
		return summary
	}
	return "[" + summary + "](" + link + ")"
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

var (
	// imageVersion is an image's name, then its tag, its digest or both
	imageVersion = regexp.MustCompile(`^([\w.{} -]+(?:/[\w.{} -]+)+)(?::v?\d[\w.+-]*(?:@sha256:\w+)?|:?[\w.-]*@sha256:\w+)$`)
)

// withoutVersion cuts an image's version, so a bump of an image alone changes no page
func withoutVersion(s string) string {
	if m := imageVersion.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

func versionKey(path string) bool {
	last := lastKey(path)
	return last == "tag" || last == "digest"
}

// seedRepository is the repository's address, for links to a line
func seedRepository(root string) (string, error) {
	const file = "infra/production/cluster/config.json"
	raw, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		return "", err
	}
	var config struct {
		SeedRepository string `yaml:"seed_repository"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil || config.SeedRepository == "" {
		return "", fmt.Errorf("%s: no seed_repository: %w", file, err)
	}
	return strings.TrimSuffix(config.SeedRepository, ".git"), nil
}
