package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ruleA = `apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata: {name: a}
spec:
  groups:
    - name: a
      rules:
        - record: not:an:alert
          expr: up
        - alert: AlertA
          expr: |
            sum(x{a="b|c"})
            > 0
          for: 5m
          labels: {severity: warning}
          annotations: {summary: A fired, description: Do the thing}
`

const lokiRulesFixture = `apiVersion: v1
kind: ConfigMap
metadata: {name: loki-audit-rules}
data:
  policy-rules.yaml: |
    groups:
      - name: p
        rules:
          - alert: AuditLogsMissing
            expr: absent(a)
            labels: {severity: critical}
            annotations: {summary: s1, description: d1}
          - alert: AuditLogsMissing
            expr: absent(b)
            labels: {severity: critical}
            annotations: {summary: s2, description: d2}
`

// fakeAlerts lays out chart directories under a temporary root and replaces render and deployed with fixtures
func fakeAlerts(t *testing.T, renders map[string]string, deploys map[string][]string) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"system/foo", "system/loki", "platform/bar"} {
		tmpl := filepath.Join(root, dir, "templates")
		if err := os.MkdirAll(tmpl, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "kind: ConfigMap\n"
		if dir != "system/loki" {
			body = "kind: PrometheusRule\n"
		}
		if err := os.WriteFile(filepath.Join(tmpl, "x.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "Chart.yaml"), []byte("name: x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	savedRender, savedDeployed := render, deployed
	t.Cleanup(func() { render, deployed = savedRender, savedDeployed })
	render = func(_, target, env string) ([]byte, error) { return []byte(renders[target+" "+env]), nil }
	deployed = func(_, env string) (func(string) bool, error) {
		return func(dir string) bool {
			for _, d := range deploys[env] {
				if d == dir {
					return true
				}
			}
			return false
		}, nil
	}
	return root
}

func alertsPage(t *testing.T, root string) string {
	t.Helper()
	pages, err := Alerts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Path != "docs/reference/generated/alerts.md" {
		t.Fatalf("pages: %+v", pages)
	}
	return string(pages[0].Content)
}

func row(t *testing.T, page, alert string) []string {
	t.Helper()
	var rows []string
	for _, l := range strings.Split(page, "\n") {
		if strings.HasPrefix(l, "| "+alert+" |") {
			rows = append(rows, l)
		}
	}
	return rows
}

func TestAlertsBothEnvironments(t *testing.T) {
	root := fakeAlerts(t, map[string]string{"system/foo prod": ruleA, "system/foo dev": ruleA},
		map[string][]string{"prod": {"system/foo"}, "dev": {"system/foo"}})
	rows := row(t, alertsPage(t, root), "AlertA")
	if len(rows) != 1 || !strings.Contains(rows[0], "| production, sandbox |") || !strings.Contains(rows[0], "| system/foo |") ||
		!strings.Contains(rows[0], "| warning | 5m |") {
		t.Fatalf("rows: %q", rows)
	}
}

func TestAlertsProductionOnly(t *testing.T) {
	root := fakeAlerts(t, map[string]string{"system/foo prod": ruleA, "system/foo dev": "kind: ConfigMap\n"},
		map[string][]string{"prod": {"system/foo"}, "dev": {"system/foo"}})
	rows := row(t, alertsPage(t, root), "AlertA")
	if len(rows) != 1 || !strings.Contains(rows[0], "| production |") {
		t.Fatalf("rows: %q", rows)
	}
	// Not deployed in the sandbox at all: production only, and the dev render is never asked for
	root = fakeAlerts(t, map[string]string{"system/foo prod": ruleA, "system/foo dev": ruleA},
		map[string][]string{"prod": {"system/foo"}})
	if rows := row(t, alertsPage(t, root), "AlertA"); len(rows) != 1 || !strings.Contains(rows[0], "| production |") {
		t.Fatalf("rows: %q", rows)
	}
}

func TestAlertsDuplicateNames(t *testing.T) {
	root := fakeAlerts(t, map[string]string{"system/loki prod": lokiRulesFixture},
		map[string][]string{"prod": {"system/loki"}})
	rows := row(t, alertsPage(t, root), "AuditLogsMissing")
	if len(rows) != 2 {
		t.Fatalf("rows: %q", rows)
	}
}

func TestAlertsLokiConfigMap(t *testing.T) {
	root := fakeAlerts(t, map[string]string{"system/loki prod": lokiRulesFixture},
		map[string][]string{"prod": {"system/loki"}})
	rows := row(t, alertsPage(t, root), "AuditLogsMissing")
	if len(rows) == 0 || !strings.Contains(rows[0], "| system/loki |") || !strings.Contains(rows[0], "| critical |") {
		t.Fatalf("rows: %q", rows)
	}
}

func TestAlertsRequireDescription(t *testing.T) {
	noDesc := strings.Replace(ruleA, ", description: Do the thing", "", 1)
	root := fakeAlerts(t, map[string]string{"system/foo prod": noDesc},
		map[string][]string{"prod": {"system/foo"}})
	_, err := Alerts(root)
	if err == nil || !strings.Contains(err.Error(), "AlertA") || !strings.Contains(err.Error(), "system/foo") {
		t.Fatalf("want an error naming AlertA and system/foo, got %v", err)
	}
}

func TestAlertsEscapes(t *testing.T) {
	root := fakeAlerts(t, map[string]string{"system/foo prod": ruleA},
		map[string][]string{"prod": {"system/foo"}})
	rows := row(t, alertsPage(t, root), "AlertA")
	if len(rows) != 1 || !strings.Contains(rows[0], `<code>sum(x{a=&#34;b\|c&#34;}) &gt; 0</code>`) {
		t.Fatalf("rows: %q", rows)
	}
}

func TestAlertsSkipSubchartRules(t *testing.T) {
	render := "---\n# Source: foo/charts/kube-prometheus-stack/templates/prometheus/rules/x.yaml\n" +
		strings.Replace(ruleA, "AlertA", "UpstreamAlert", 1) +
		"---\n# Source: foo/templates/rule.yaml\n" + ruleA
	root := fakeAlerts(t, map[string]string{"system/foo prod": render},
		map[string][]string{"prod": {"system/foo"}})
	page := alertsPage(t, root)
	if len(row(t, page, "UpstreamAlert")) != 0 || len(row(t, page, "AlertA")) != 1 {
		t.Fatalf("page: %s", page)
	}
}

func TestAlertsMarkdownInert(t *testing.T) {
	rule := strings.NewReplacer(
		`sum(x{a="b|c"})`, "sum(count_over_time({job=\"a\"} | json | __error__=\"\" | user!~\"x.*|y.*\" | line_format `[x]` [5m]))",
		"Do the thing", "open kargo.<domain> *now*",
		"A fired", "a_b_c fired",
	).Replace(ruleA)
	root := fakeAlerts(t, map[string]string{"system/foo prod": rule},
		map[string][]string{"prod": {"system/foo"}})
	rows := row(t, alertsPage(t, root), "AlertA")
	if len(rows) != 1 {
		t.Fatalf("rows: %q", rows)
	}
	r := rows[0]
	for _, bad := range []string{"*", "__error__", "`", "<domain>", "a_b_c", "[5m]"} {
		if strings.Contains(r, bad) {
			t.Errorf("Markdown could act on %q in %s", bad, r)
		}
	}
	for _, want := range []string{"&#95;&#95;error&#95;&#95;", "&#42;", "&#96;", "&lt;domain&gt;", "&#91;5m&#93;"} {
		if !strings.Contains(r, want) {
			t.Errorf("row lacks %q: %s", want, r)
		}
	}
}
