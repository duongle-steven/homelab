package docsgen

import (
	"strings"
	"testing"
)

// valuesFixture is a checkout with one component, system/x on chart web, deployed in envs; files add to or replace its own
func valuesFixture(t *testing.T, envs string, files map[string]string) string {
	t.Helper()
	web := archive(t, t.TempDir(), "web-1.0.0.tgz", "web", map[string]string{
		"Chart.yaml":  "name: web\n",
		"values.yaml": "replicas: 1\nresources: {}\nimage: {repository: r/web, tag: 1.0.0}\nargs: [--a]\n",
	})
	root := fixtureChart(t, `annotations:
  homelab/name: "X"
  homelab/description: "What x does"
  homelab/docs: how-to/operate/x
dependencies:
  - {name: web, version: 1.0.0, repository: https://zotregistry.dev/helm-charts}
`, web)
	writeFiles(t, root, map[string]string{
		"infra/production/cluster/config.json": `{"seed_repository": "https://github.com/o/r"}`,
		"system/argocd/values.yaml":            "argocd-apps: {applicationsets: {apps: {template: {spec: {sources: [{repoURL: https://zotregistry.dev/helm-charts, chart: web, targetRevision: 1.0.0}]}}}}}\n",
	})
	writeFiles(t, root, files)
	old := deployed
	deployed = func(_, env string) (func(string) bool, error) {
		return func(dir string) bool { return dir == "system/x" && strings.Contains(" "+envs+" ", " "+env+" ") }, nil
	}
	t.Cleanup(func() { deployed = old })
	return root
}

func valuesPage(t *testing.T, root, name string) string {
	t.Helper()
	pages, err := Values(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		if p.Path == Dir+"/values/"+name+".md" {
			return string(p.Content)
		}
	}
	t.Fatalf("no page %s", name)
	return ""
}

func wantAll(t *testing.T, page string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(page, w) {
			t.Errorf("missing: %s\n%s", w, page)
		}
	}
}

func TestValuesPage(t *testing.T) {
	root := valuesFixture(t, "prod dev testbed", map[string]string{
		"system/x/values.yaml": `web:
  # Two, on different nodes
  replicas: 2
  enabled: true
  server:
    securityContext:
      allowPrivilegeEscalation: false
    host: example
own: 5  # the wrapper's own
`,
		"system/x/values-local.yaml": "web:\n  # A local one\n  server:\n    host: local\n",
		"system/x/values-dev.yaml":   "web:\n  replicas: 1\n  extra: 3m  # only here\n",
	})
	want := Header + `# X

What x does. See [its guide](../../../how-to/operate/x.md).

Chart: web 1.0.0 ([all its values](https://artifacthub.io/packages/helm/zot/web/1.0.0?modal=values)). Below is what this
repository sets; the rest is the chart's default. Files: ` + "`system/x/values.yaml`, `system/x/values-local.yaml`, `system/x/values-dev.yaml`" + `.

## ` + "`web`" + `

| Value | Chart's default | Production | Sandbox | Testbed | Why |
| --- | --- | --- | --- | --- | --- |
| <code>web.replicas</code> | <code>1</code> | <code>2</code> | <code>1</code> | same | Two, on different nodes. Sandbox: not explained yet |
| <code>web.enabled</code> | not in the chart | <code>true</code> | same | same | not explained yet |
| <code>web.extra</code> | not in the chart | not set | <code>3m</code> | not set | Sandbox: only here |

## ` + "`web.server`" + `

| Value | Chart's default | Production | Sandbox | Testbed | Why |
| --- | --- | --- | --- | --- | --- |
| <code>web.server.securityContext.allowPrivilegeEscalation</code> | not in the chart | <code>false</code> | same | same | [the house's standard](../../../how-to/operate/policy.md) |
| <code>web.server.host</code> | not in the chart | <code>example</code> | <code>local</code> | <code>local</code> | Sandbox and testbed: A local one |

## The chart's own values

| Value | Chart's default | Production | Sandbox | Testbed | Why |
| --- | --- | --- | --- | --- | --- |
| <code>own</code> | not in the chart | <code>5</code> | same | same | the wrapper&#39;s own |
`
	if got := valuesPage(t, root, "x"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestValuesColumns(t *testing.T) {
	files := map[string]string{"system/x/values.yaml": "web:\n  replicas: 2\n", "system/x/values-dev.yaml": "web:\n  replicas: 1\n"}
	for envs, want := range map[string]string{
		"dev":              "| Value | Chart's default | Sandbox | Why |",
		"prod":             "| Value | Chart's default | Production | Why |",
		"prod testbed":     "| Value | Chart's default | Production | Why |",
		"prod dev testbed": "| Value | Chart's default | Production | Sandbox | Why |",
	} {
		t.Run(envs, func(t *testing.T) {
			page := valuesPage(t, valuesFixture(t, envs, files), "x")
			wantAll(t, page, want)
			if envs == "prod" && strings.Contains(page, "Sandbox") {
				t.Error("the sandbox's reasons show only where it deploys the component")
			}
		})
	}
	if _, err := Values(valuesFixture(t, "", files)); err == nil || !strings.Contains(err.Error(), "system/x") {
		t.Errorf("a component no environment deploys is named: %v", err)
	}
}

func TestValuesBootstrap(t *testing.T) {
	root := valuesFixture(t, "prod", map[string]string{
		"system/x/values.yaml":           "web:\n  replicas: 2\n",
		"system/argocd/Chart.yaml":       "annotations: {homelab/name: Argo CD, homelab/description: Deploys}\n",
		"system/argocd/values-dev.yaml":  "a: 1\n",
		"system/argocd/values-seed.yaml": "a: 2\n",
	})
	wantAll(t, valuesPage(t, root, "argocd"), "Production | Sandbox", "`system/argocd/values-seed.yaml`")
}

func TestValuesCells(t *testing.T) {
	long := "  s: |\n" + strings.Repeat("    line\n", 40)
	root := valuesFixture(t, "prod", map[string]string{"system/x/values.yaml": "web:\n" +
		"  pipe: a|b\n  html: <x>\n  template: '{{ .Values.global.baseDomain }}'\n  tick: '`q`'\n  blank: ''\n  nothing:\n  none: []\n" +
		"  five: [a, b, c, d, e]\n  six: [a, b, c, d, e, f]\n  maps:\n    - a: 1\n" + long +
		"  args: [--b]\n  image:\n    repository: r/app:1.2.3@sha256:ab\n    tag: 9.9.9\n    digest: sha256:cd\n" +
		"  images: ['docker.io/library/app:v1.2', 'tcp-tls:9.9.9.9:853#dns']\nrawResources:\n  p:\n    kind: Policy\n"})
	page := valuesPage(t, root, "x")
	link := "https://github.com/o/r/blob/master/system/x/values.yaml#L"
	wantAll(t, page, `<code>a\|b</code>`, "<code>&lt;x&gt;</code>", "<code>{{ .Values.global.baseDomain }}</code>", "<code>&#96;q&#96;</code>",
		"| empty |", "| <code>null</code> |", "| <code>&#91;&#93;</code> |",
		"<code>a</code>, <code>b</code>, <code>c</code>, <code>d</code>, <code>e</code> |",
		"[6 entries]("+link+"10)", "[1 entry]("+link+"11)", "[text, 40 lines]("+link+"13)", "[a Policy]("+link,
		"<code>--a</code> | <code>--b</code>", "<code>r/app</code>", "<code>docker.io/library/app</code>, <code>tcp-tls:9.9.9.9:853#dns</code>")
	for _, gone := range []string{"1.2.3", "9.9.9 ", "9.9.9<", "sha256", "v1.2", "image.tag", "image.digest"} {
		if strings.Contains(page, gone) {
			t.Errorf("an image's version shows: %s", gone)
		}
	}
}

// attr_list (mkdocs.yml) takes a cell's trailing {...} for HTML attributes, and drops the text
func TestValuesReasonKeepsBraces(t *testing.T) {
	root := valuesFixture(t, "prod", map[string]string{"system/x/values.yaml": "web:\n  # Each: {host: <label>, reason: ...}\n  replicas: 2\n"})
	wantAll(t, valuesPage(t, root, "x"), "| Each: &#123;host: &lt;label&gt;, reason: ...&#125; |")
}

func TestValuesMapOverEmpty(t *testing.T) {
	root := valuesFixture(t, "prod dev", map[string]string{"system/x/values.yaml": "web:\n  labels: {}\n  gone: 1\n",
		"system/x/values-dev.yaml": "web:\n  labels: {a: b}\n  gone: null\n"})
	page := valuesPage(t, root, "x")
	wantAll(t, page, "| <code>web.labels</code> | not in the chart | <code>{}</code> | below |", "<code>web.gone</code> | not in the chart | <code>1</code> | <code>null</code> |",
		"| <code>web.labels.a</code> | not in the chart | not set | <code>b</code> |")
}

func TestValuesApps(t *testing.T) {
	root := valuesFixture(t, "prod", map[string]string{"system/x/values.yaml": "a: 1\n",
		"apps/y.yaml": "homelab:\n  - {name: Y, description: What y does, docs: apps/y}\ncontrollers:\n  # One\n  replicas: 1\nport: 80\n"})
	page := valuesPage(t, root, "app-y")
	wantAll(t, page, "# Y\n\nWhat y does. See [its guide](../../../apps/y.md).", "| Value | Chart's default | Value set | Why |",
		"| <code>controllers.replicas</code> | not in the chart | <code>1</code> | One |", "## Top level")
	index := valuesPage(t, root, "index")
	wantAll(t, index, "[X](x.md)", "[Y](app-y.md)", "does not say which apps a homelab runs")
}

// system/egress is a source of every Application in production and the sandbox, not a directory the root ApplicationSet lists
func TestDeployedCountsSharedSources(t *testing.T) {
	for _, env := range []string{"prod", "dev"} {
		deploys, err := deployed("../../..", env)
		if err != nil {
			t.Fatal(err)
		}
		if !deploys("system/egress") {
			t.Errorf("%s: system/egress is deployed", env)
		}
	}
}
