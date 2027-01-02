package docsgen

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

// source is a pinned chart
type source struct{ Name, Version, Repo string }

// dependency is a chart Chart.yaml pins; our values for it sit under its alias, or else its name
type dependency struct {
	Name       string `yaml:"name"`
	Alias      string `yaml:"alias"`
	Version    string `yaml:"version"`
	Repository string `yaml:"repository"`
}

func (d dependency) key() string {
	if d.Alias != "" {
		return d.Alias
	}
	return d.Name
}

// chartArchives are the archives of the charts a component or app file pins, downloaded when missing (replaced in tests)
var chartArchives = func(root, target string) ([]string, error) {
	cmd := exec.Command(filepath.Join(root, "scripts", "render-chart"), target)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "HOMELAB_RENDER_ARCHIVES=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("charts of %s: %w: %s", target, err, strings.TrimSpace(stderr.String()))
	}
	return strings.Fields(string(out)), nil
}

// readDependencies reads the charts target (system/blocky, apps/ntfy.yaml) pins. An app's is the one the ApplicationSet
// "apps" deploys every app file with
func readDependencies(root, target string) ([]dependency, error) {
	if !strings.HasSuffix(target, ".yaml") {
		raw, err := os.ReadFile(filepath.Join(root, target, "Chart.yaml"))
		if err != nil {
			return nil, err
		}
		var chart struct{ Dependencies []dependency }
		if err := yaml.Unmarshal(raw, &chart); err != nil {
			return nil, fmt.Errorf("%s/Chart.yaml: %w", target, err)
		}
		return chart.Dependencies, nil
	}
	const file = "system/argocd/values.yaml"
	raw, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if len(doc.Content) == 1 {
		if sources, ok := defaultOf(doc.Content[0], "argocd-apps.applicationsets.apps.template.spec.sources"); ok && len(sources.Content) > 0 {
			s := sources.Content[0]
			d := dependency{Name: scalar(field(s, "chart")), Version: scalar(field(s, "targetRevision")), Repository: scalar(field(s, "repoURL"))}
			if d.Name != "" && d.Version != "" {
				return []dependency{d}, nil
			}
		}
	}
	return nil, fmt.Errorf("%s: the ApplicationSet apps names no chart", file)
}

func readSources(root, target string) ([]source, error) {
	deps, err := readDependencies(root, target)
	if err != nil {
		return nil, err
	}
	var out []source
	for _, d := range deps {
		out = append(out, source{Name: d.Name, Version: d.Version, Repo: d.Repository})
	}
	return out, nil
}

// chartDefaults is what target's pinned charts set by themselves, under the keys our values use
func chartDefaults(root, target string) (*yaml.Node, []source, error) {
	deps, err := readDependencies(root, target)
	if err != nil {
		return nil, nil, err
	}
	sources, err := readSources(root, target)
	if err != nil {
		return nil, nil, err
	}
	defaults := &yaml.Node{Kind: yaml.MappingNode}
	if len(deps) == 0 {
		return defaults, nil, nil
	}
	archives, err := chartArchives(root, target)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range deps {
		// The archive's name holds the version as the chart wrote it, Chart.yaml's pin with or without its v
		version := strings.TrimPrefix(d.Version, "v")
		var values *yaml.Node
		for _, a := range archives {
			if base := filepath.Base(a); base != d.Name+"-"+version+".tgz" && base != d.Name+"-v"+version+".tgz" {
				continue
			}
			files, err := readArchive(a)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", a, err)
			}
			if values, err = packagedValues(files, d.Name); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", a, err)
			}
		}
		if values == nil {
			return nil, nil, fmt.Errorf("%s: no archive %s-%s.tgz among its charts", target, d.Name, version)
		}
		if strings.HasSuffix(target, ".yaml") {
			return values, sources, nil
		}
		defaults.Content = append(defaults.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: d.key()}, values)
	}
	return defaults, sources, nil
}

// readArchive holds a packaged chart's values.yaml and Chart.yaml files, its packaged charts' included
func readArchive(file string) (map[string][]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return readTar(f)
}

func readTar(r io.Reader) (map[string][]byte, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		name := path.Clean(h.Name)
		dir, base := path.Split(name)
		switch {
		case base == "values.yaml" || base == "Chart.yaml":
			if files[name], err = io.ReadAll(tr); err != nil {
				return nil, err
			}
		case strings.HasSuffix(dir, "/charts/") && strings.HasSuffix(base, ".tgz"):
			packed, err := readTar(tr)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			for n, body := range packed {
				files[dir+n] = body
			}
		}
	}
}

// packagedValues is a chart's values.yaml over its own charts' (a parent's value wins, as in Helm)
func packagedValues(files map[string][]byte, dir string) (*yaml.Node, error) {
	values, err := mapping(files[dir+"/values.yaml"])
	if err != nil {
		return nil, fmt.Errorf("%s/values.yaml: %w", dir, err)
	}
	var chart struct{ Dependencies []dependency }
	if err := yaml.Unmarshal(files[dir+"/Chart.yaml"], &chart); err != nil {
		return nil, fmt.Errorf("%s/Chart.yaml: %w", dir, err)
	}
	below := &yaml.Node{Kind: yaml.MappingNode}
	for _, d := range chart.Dependencies {
		sub := dir + "/charts/" + d.Name
		if files[sub+"/Chart.yaml"] == nil {
			continue // not packaged: nothing to read
		}
		n, err := packagedValues(files, sub)
		if err != nil {
			return nil, err
		}
		below.Content = append(below.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: d.key()}, n)
	}
	return overlay(below, values, true), nil
}

// mapping parses a values file's mapping, an empty one when it holds none
func mapping(raw []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	return doc.Content[0], nil
}

// overlay merges over onto base the way Helm merges values files: maps merge, lists and the rest replace, a null too
// (what base set there is gone). A null in a chart's own values.yaml leaves its subchart's default instead: nullKeeps
func overlay(base, over *yaml.Node, nullKeeps bool) *yaml.Node {
	base, over = resolved(base), resolved(over)
	if nullKeeps && over.Kind == yaml.ScalarNode && over.Tag == "!!null" {
		return base
	}
	if base.Kind != yaml.MappingNode || over.Kind != yaml.MappingNode {
		return over
	}
	out := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	overs := map[string]*yaml.Node{}
	for _, p := range pairsOf(over) {
		overs[p[0].Value] = p[1]
	}
	for _, p := range pairsOf(base) {
		v := p[1]
		if o, ok := overs[p[0].Value]; ok {
			v = overlay(v, o, nullKeeps)
			delete(overs, p[0].Value)
		}
		out.Content = append(out.Content, p[0], v)
	}
	for _, p := range pairsOf(over) {
		if _, left := overs[p[0].Value]; left {
			out.Content = append(out.Content, p[0], p[1])
		}
	}
	return out
}

// defaultOf finds a dotted path in a values tree
func defaultOf(values *yaml.Node, dotted string) (*yaml.Node, bool) {
	n := values
	for _, key := range splitPath(dotted) {
		if n == nil || resolved(n).Kind != yaml.MappingNode {
			return nil, false
		}
		var next *yaml.Node
		for _, p := range pairsOf(resolved(n)) {
			if p[0].Value == key {
				next = p[1]
			}
		}
		if next == nil {
			return nil, false
		}
		n = next
	}
	return resolved(n), true
}

// upstreamPages are the repositories' names on Artifact Hub, whose page of a chart's version shows its default values
var upstreamPages = map[string]string{
	"https://argoproj.github.io/argo-helm":                       "argo",
	"https://charts.jetstack.io":                                 "cert-manager",
	"https://piraeus.io/helm-charts":                             "piraeus-charts",
	"https://kubernetes-sigs.github.io/external-dns":             "external-dns",
	"https://falcosecurity.github.io/charts":                     "falcosecurity",
	"https://blob.istio.io/istio-release/charts":                 "istio-official",
	"https://kyverno.github.io/kyverno":                          "kyverno",
	"https://grafana-community.github.io/helm-charts":            "grafana-community",
	"https://prometheus-community.github.io/helm-charts":         "prometheus-community",
	"https://open-telemetry.github.io/opentelemetry-helm-charts": "opentelemetry-helm",
	"https://charts.rook.io/release":                             "rook",
	"https://ceph.github.io/ceph-csi-operator":                   "ceph-csi-operator",
	"https://aquasecurity.github.io/helm-charts":                 "trivy-operator",
	"https://vmware-tanzu.github.io/helm-charts":                 "vmware-tanzu",
	"https://backstage.github.io/charts":                         "backstage",
	"https://cloudnative-pg.github.io/charts":                    "cloudnative-pg",
	"https://charts.external-secrets.io":                         "external-secrets-operator",
	"oci://code.forgejo.org/forgejo-helm":                        "forgejo-helm",
	"oci://ghcr.io/akuity/kargo-charts":                          "kargo",
	"oci://ghcr.io/pando85/helm-charts":                          "kaniop",
	"https://openbao.github.io/openbao-helm":                     "openbao",
	"https://zotregistry.dev/helm-charts":                        "zot",
}

// upstreamLink is the page holding the chart's full default values at its version, "" when its repository is not in
// upstreamPages (TestUpstreamLinks)
func upstreamLink(s source) string {
	version := strings.TrimPrefix(s.Version, "v")
	if s.Repo == "https://bjw-s-labs.github.io/helm-charts" { // not on Artifact Hub
		return "https://github.com/bjw-s-labs/helm-charts/blob/" + s.Name + "-" + version + "/charts/other/" + s.Name + "/values.yaml"
	}
	if page := upstreamPages[strings.TrimSuffix(s.Repo, "/")]; page != "" {
		return "https://artifacthub.io/packages/helm/" + page + "/" + s.Name + "/" + version + "?modal=values"
	}
	return ""
}
