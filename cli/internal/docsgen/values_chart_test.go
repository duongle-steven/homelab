package docsgen

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// archive writes a chart's .tgz, its files under the chart's own directory as Helm packages them
func archive(t *testing.T, dir, file, chart string, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: chart + "/" + name, Mode: 0o600, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, file)
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// fixtureChart is a component whose Chart.yaml is body, its charts' archives those given
func fixtureChart(t *testing.T, body string, archives ...string) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"system/x/Chart.yaml": body})
	old := chartArchives
	chartArchives = func(string, string) ([]string, error) { return archives, nil }
	t.Cleanup(func() { chartArchives = old })
	return root
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChartDefaults(t *testing.T) {
	dir := t.TempDir()
	web := archive(t, dir, "web-1.0.0.tgz", "web", map[string]string{
		"Chart.yaml":                  "name: web\ndependencies: [{name: db, alias: store}, {name: cache}]\n",
		"values.yaml":                 "a: 1\nstore: {size: 2Gi, kept: null}\n",
		"charts/db/Chart.yaml":        "name: db\n",
		"charts/db/values.yaml":       "size: 1Gi\nkeep: true\nkept: 4\n",
		"charts/cache/values.yaml":    "ttl: 5m\n",
		"charts/cache/Chart.yaml":     "name: cache\n",
		"templates/NOTES.txt":         "",
		"charts/db/files/values.yaml": "wrong: 1\n",
	})
	root := fixtureChart(t, "dependencies:\n  - {name: web, version: v1.0.0, repository: https://r}\n  - {name: web, version: 1.0.0, repository: https://r, alias: front}\n", web)
	defaults, sources, err := chartDefaults(root, "system/x")
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 || sources[0] != (source{Name: "web", Version: "v1.0.0", Repo: "https://r"}) {
		t.Errorf("sources: %+v", sources)
	}
	for path, want := range map[string]string{
		"web.a": "1", "front.a": "1", "web.store.size": "2Gi", "web.store.keep": "true", "web.store.kept": "4", "web.cache.ttl": "5m",
		"web.db.size": "", "web.nothing": "", "other.a": "",
	} {
		n, ok := defaultOf(defaults, path)
		if ok != (want != "") || ok && n.Value != want {
			t.Errorf("%s: %v %v, want %q", path, n, ok, want)
		}
	}
}

// An archive's name holds the version as its chart wrote it, with or without the v
func TestChartDefaultsVersionWithV(t *testing.T) {
	tgz := archive(t, t.TempDir(), "web-v1.0.0.tgz", "web", map[string]string{"Chart.yaml": "name: web\n", "values.yaml": "a: 1\n"})
	root := fixtureChart(t, "dependencies:\n  - {name: web, version: 1.0.0, repository: https://r}\n", tgz)
	defaults, _, err := chartDefaults(root, "system/x")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := defaultOf(defaults, "web.a"); !ok {
		t.Error("web.a not found")
	}
}

func TestChartDefaultsWithoutCharts(t *testing.T) {
	root := fixtureChart(t, "name: x\n")
	defaults, sources, err := chartDefaults(root, "system/x")
	if err != nil || len(sources) != 0 {
		t.Fatal(sources, err)
	}
	if _, ok := defaultOf(defaults, "a"); ok {
		t.Error("a wrapper without charts has no defaults")
	}
}

func TestChartDefaultsMissingArchive(t *testing.T) {
	root := fixtureChart(t, "dependencies:\n  - {name: web, version: 1.0.0, repository: https://r}\n")
	if _, _, err := chartDefaults(root, "system/x"); err == nil || !strings.Contains(err.Error(), "web-1.0.0.tgz") {
		t.Errorf("a missing archive is named: %v", err)
	}
}

func TestAppDefaults(t *testing.T) {
	tgz := archive(t, t.TempDir(), "app-template-5.5.2.tgz", "app-template", map[string]string{"Chart.yaml": "name: app-template\n", "values.yaml": "a: 1\n"})
	root := fixtureChart(t, "name: x\n", tgz)
	writeFiles(t, root, map[string]string{"system/argocd/values.yaml": `argocd-apps:
  applicationsets:
    apps:
      template:
        spec:
          sources:
            - {repoURL: https://r, chart: app-template, targetRevision: 5.5.2}
`})
	defaults, sources, err := chartDefaults(root, "apps/ntfy.yaml")
	if err != nil || len(sources) != 1 || sources[0] != (source{Name: "app-template", Version: "5.5.2", Repo: "https://r"}) {
		t.Fatal(sources, err)
	}
	if n, ok := defaultOf(defaults, "a"); !ok || n.Value != "1" {
		t.Error("app-template's defaults are at the top level")
	}
}

func TestOverlayAsHelm(t *testing.T) {
	node := func(s string) *yaml.Node {
		var d yaml.Node
		if err := yaml.Unmarshal([]byte(s), &d); err != nil {
			t.Fatal(err)
		}
		return d.Content[0]
	}
	got := overlay(node("a: {x: 1, y: 2}\nl: [1, 2]\nkeep: 3\ns: 4\n"), node("a: {y: 5, z: 6}\nl: [9]\nkeep: null\nnew: 7\ns: {m: 1}\n"), false)
	out, err := yaml.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	a := m["a"].(map[string]any)
	if a["x"] != 1 || a["y"] != 5 || a["z"] != 6 || len(m["l"].([]any)) != 1 || m["keep"] != nil || m["new"] != 7 || m["s"].(map[string]any)["m"] != 1 {
		t.Errorf("%v", m)
	}
}

// TestUpstreamLinks: every pinned chart has a page for its version
func TestUpstreamLinks(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	charts, _ := filepath.Glob(filepath.Join(root, "*", "*", "Chart.yaml"))
	targets := []string{"apps/ntfy.yaml"}
	for _, c := range charts {
		rel, _ := filepath.Rel(root, filepath.Dir(c))
		targets = append(targets, rel)
	}
	link := regexp.MustCompile(`^https://\S+[/-]\d+\.\d+\.\d+`)
	n := 0
	for _, target := range targets {
		sources, err := readSources(root, target)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range sources {
			if got := upstreamLink(s); !link.MatchString(got) {
				t.Errorf("%s: %s %s: no page for this version: %q (add its repository to upstreamPages)", target, s.Name, s.Repo, got)
			}
			n++
		}
	}
	if n < 30 {
		t.Errorf("read only %d pinned charts", n)
	}
}
