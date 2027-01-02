package docsgen

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/duongle-steven/homelab/cli/internal/guard"
)

// The environments an alert can run in, as scripts/render-chart names them, and as the page shows them; the testbed
// runs no monitoring
var alertEnvs = []struct{ name, shown string }{{"prod", "production"}, {"dev", "sandbox"}}

// lokiRules is the ConfigMap holding Loki's own alert rules (system/loki/files/*-rules.yaml)
const lokiRules = "loki-audit-rules"

// inertMarkdown turns what Markdown acts on even inside raw HTML (emphasis, code spans, links, escapes) into entities
var inertMarkdown = strings.NewReplacer("*", "&#42;", "_", "&#95;", "`", "&#96;", "[", "&#91;", "]", "&#93;", `\`, "&#92;")

// inert makes a rule's text show as written: HTML-escaped (a description names kargo.<domain>), then Markdown-inert
// (LogQL's .* and __error__, Falco's backticks)
func inert(s string) string { return inertMarkdown.Replace(html.EscapeString(s)) }

// sourceRe reads the template Helm names above each rendered document
var sourceRe = regexp.MustCompile(`(?m)^# Source: (\S+)`)

// render renders a chart directory for an environment the way Argo CD does (replaced in tests)
var render = renderChart

// deployed says which chart directories an environment's Argo CD deploys (replaced in tests)
var deployed = func(root, env string) (func(string) bool, error) {
	d, err := guard.ReadDeployed(root, env)
	if err != nil {
		return nil, err
	}
	return func(dir string) bool {
		// A source of every Application, such as system/egress, is no directory of its own
		return d.Deploys(dir) || slices.Contains(d.Sources, dir)
	}, nil
}

func renderChart(root, target, env string) ([]byte, error) {
	var err error
	// Chart downloads sometimes reset the connection: try three times
	for attempt := 0; attempt < 3; attempt++ {
		cmd := exec.Command(filepath.Join(root, "scripts", "render-chart"), target, env)
		cmd.Dir = root
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		var out []byte
		if out, err = cmd.Output(); err == nil {
			return out, nil
		}
		err = fmt.Errorf("render %s (%s): %w: %s", target, env, err, strings.TrimSpace(stderr.String()))
		if attempt < 2 {
			time.Sleep(5 * time.Second)
		}
	}
	return nil, err
}

type rule struct {
	Alert       string            `yaml:"alert"`
	Expr        string            `yaml:"expr"`
	For         string            `yaml:"for"`
	Labels      map[string]string `yaml:"labels"`
	Annotations map[string]string `yaml:"annotations"`
}

type ruleGroups struct {
	Groups []struct {
		Rules []rule `yaml:"rules"`
	} `yaml:"groups"`
}

type manifest struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec ruleGroups        `yaml:"spec"`
	Data map[string]string `yaml:"data"`
}

// ruleComponents are the chart directories under system/ and platform/ with a PrometheusRule template, and system/loki
func ruleComponents(root string) ([]string, error) {
	templates, err := filepath.Glob(filepath.Join(root, "*", "*", "templates", "*.yaml"))
	if err != nil {
		return nil, err
	}
	set := map[string]bool{"system/loki": true}
	for _, tmpl := range templates {
		dir, _ := filepath.Rel(root, filepath.Dir(filepath.Dir(tmpl)))
		dir = filepath.ToSlash(dir)
		if !strings.HasPrefix(dir, "system/") && !strings.HasPrefix(dir, "platform/") {
			continue
		}
		raw, err := os.ReadFile(tmpl)
		if err != nil {
			return nil, err
		}
		if bytes.Contains(raw, []byte("kind: PrometheusRule")) {
			set[dir] = true
		}
	}
	var dirs []string
	for d := range set {
		if _, err := os.Stat(filepath.Join(root, d, "Chart.yaml")); err == nil {
			dirs = append(dirs, d)
		}
	}
	slices.Sort(dirs)
	return dirs, nil
}

// alertRules are the alerting rules of one render: its PrometheusRules' and Loki's ConfigMap's
func alertRules(raw []byte) ([]rule, error) {
	var rules []rule
	add := func(g ruleGroups) {
		for _, grp := range g.Groups {
			for _, r := range grp.Rules {
				if r.Alert != "" {
					rules = append(rules, r)
				}
			}
		}
	}
	for _, doc := range bytes.Split(raw, []byte("\n---")) {
		// A subchart's rules (kube-prometheus-stack's defaults) are not ours: Helm names each document's template
		if source := sourceRe.FindSubmatch(doc); source != nil && bytes.Contains(source[1], []byte("/charts/")) {
			continue
		}
		var m manifest
		if err := yaml.Unmarshal(doc, &m); err != nil {
			return nil, err
		}
		switch {
		case m.Kind == "PrometheusRule":
			add(m.Spec)
		case m.Kind == "ConfigMap" && m.Metadata.Name == lokiRules:
			keys := make([]string, 0, len(m.Data))
			for k := range m.Data {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				var g ruleGroups
				if err := yaml.Unmarshal([]byte(m.Data[k]), &g); err != nil {
					return nil, fmt.Errorf("%s/%s: %w", lokiRules, k, err)
				}
				add(g)
			}
		}
	}
	return rules, nil
}

// Alerts is docs/reference/generated/alerts.md: our own alerting rules, as each environment renders them
func Alerts(root string) ([]Page, error) {
	dirs, err := ruleComponents(root)
	if err != nil {
		return nil, err
	}
	type found struct {
		component string
		rule      rule
		envs      []string
	}
	byKey := map[string]*found{}
	for _, env := range alertEnvs {
		deploys, err := deployed(root, env.name)
		if err != nil {
			return nil, err
		}
		for _, dir := range dirs {
			if !deploys(dir) {
				continue
			}
			raw, err := render(root, dir, env.name)
			if err != nil {
				return nil, err
			}
			rules, err := alertRules(raw)
			if err != nil {
				return nil, fmt.Errorf("%s (%s): %w", dir, env.name, err)
			}
			for _, r := range rules {
				if r.Annotations["summary"] == "" || r.Annotations["description"] == "" {
					return nil, fmt.Errorf("%s in %s: an alert of ours needs a summary and a description", r.Alert, dir)
				}
				key := dir + "\x00" + r.Alert + "\x00" + r.Expr
				f, ok := byKey[key]
				if !ok {
					f = &found{component: dir, rule: r}
					byKey[key] = f
				}
				f.envs = append(f.envs, env.shown)
			}
		}
	}
	all := make([]*found, 0, len(byKey))
	for _, f := range byKey {
		all = append(all, f)
	}
	slices.SortFunc(all, func(a, b *found) int {
		if c := strings.Compare(a.rule.Alert, b.rule.Alert); c != 0 {
			return c
		}
		if c := strings.Compare(a.component, b.component); c != 0 {
			return c
		}
		return strings.Compare(a.rule.Expr, b.rule.Expr)
	})
	var rows [][]string
	for _, f := range all {
		r := f.rule
		forDur := r.For
		if forDur == "" {
			forDur = "—"
		}
		expr := "<code>" + inert(strings.Join(strings.Fields(r.Expr), " ")) + "</code>"
		rows = append(rows, []string{r.Alert, strings.Join(f.envs, ", "), r.Labels["severity"], forDur, f.component,
			inert(r.Annotations["summary"]), inert(r.Annotations["description"]), expr})
	}
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("# Alerts\n\n")
	b.WriteString("The homelab's own alerting rules (its components' `PrometheusRule`s and Loki's rules), as Argo CD renders " +
		"them in each environment; kube-prometheus-stack's default rules link their own runbooks and are left out. " +
		"The description says what to do first. See [alerts](../../how-to/operate/alerts.md).\n\n")
	b.WriteString(table([]string{"Alert", "Environments", "Severity", "For", "Component", "Summary", "Description", "Expression"}, rows))
	return []Page{{Path: Dir + "/alerts.md", Content: []byte(b.String())}}, nil
}
