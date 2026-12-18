package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// renderFalco renders system/falco for env ("", dev or testbed) with extra helm args and runs a yq expression on it
func renderFalco(t *testing.T, env, expr string, args ...string) string {
	t.Helper()
	if env == "" {
		env = "prod"
	}
	cmd := exec.Command("sh", append([]string{"-c", `expr="$1"; shift; scripts/render-chart system/falco "$@" | yq -N "$expr"`, "sh", expr, env}, args...)...)
	cmd.Dir = repo.Root()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	return strings.TrimSpace(string(out))
}

// docs/superpowers/specs/2026-11-10-runtime-detection-design.md: the modern eBPF driver, JSON events from warning up, no
// download at runtime, no other component, the accepted rules mounted; the testbed renders no kind whose CRD it lacks
func TestFalcoRender(t *testing.T) {
	t.Parallel()
	// The chart's appVersion from charts/, which the render below fetches once (no network after that)
	render.Yq(t, "system/falco", "", ".kind")
	appVersion := strings.TrimSpace(func() string {
		cmd := exec.Command("bash", "-o", "pipefail", "-c", `helm show chart system/falco/charts/falco-"$(yq '.dependencies[0].version' system/falco/Chart.yaml)".tgz | yq .appVersion`)
		cmd.Dir = repo.Root()
		out, err := cmd.Output()
		require.NoError(t, err)
		return string(out)
	}())
	for _, env := range []string{"", "dev", "testbed"} {
		t.Run("env="+env, func(t *testing.T) {
			config := renderFalco(t, env, `select(.kind == "ConfigMap" and .metadata.name == "falco") | .data["falco.yaml"]`)
			require.NotEmpty(t, config, "no ConfigMap falco")
			var falco struct {
				Engine struct {
					Kind string `yaml:"kind"`
				} `yaml:"engine"`
				JSONOutput bool     `yaml:"json_output"`
				Priority   string   `yaml:"priority"`
				RulesFiles []string `yaml:"rules_files"`
			}
			require.NoError(t, yaml.Unmarshal([]byte(config), &falco))
			assert.Equal(t, "modern_ebpf", falco.Engine.Kind)
			assert.True(t, falco.JSONOutput)
			assert.Equal(t, "warning", falco.Priority)
			assert.Contains(t, falco.RulesFiles, "/etc/falco/falco_rules.yaml")
			assert.Contains(t, falco.RulesFiles, "/etc/falco/rules.d")
			assert.Contains(t, config, "/run/k3s/containerd/containerd.sock")

			containers := renderFalco(t, env, `select(.kind == "DaemonSet") | .spec.template.spec | [.initContainers[]?.name, .containers[].name] | .[]`)
			assert.NotContains(t, containers, "falcoctl-artifact-install")
			assert.NotContains(t, containers, "falcoctl-artifact-follow")
			assert.Empty(t, renderFalco(t, env, `select(.kind == "Deployment") | .metadata.name`), "no sidekick or metacollector")
			image := renderFalco(t, env, `select(.kind == "DaemonSet") | .spec.template.spec.containers[] | select(.name == "falco") | .image`)
			assert.True(t, strings.HasSuffix(image, ":"+appVersion), "image %s pins Falco %s", image, appVersion)
			assert.Equal(t, "falco-accepted-rules",
				renderFalco(t, env, `select(.kind == "DaemonSet") | .spec.template.spec.volumes[] | select(.configMap.name == "falco-accepted-rules") | .configMap.name`))

			// The vendored rules ride in the accepted rules' ConfigMap, before the accepted entries
			files, err := filepath.Glob(filepath.Join(repo.Root(), "system/falco/files/*.yaml"))
			require.NoError(t, err)
			for _, f := range files {
				assert.NotEmpty(t, renderFalco(t, env, `select(.kind == "ConfigMap" and .metadata.name == "falco-accepted-rules") | .data["`+filepath.Base(f)+`"]`), filepath.Base(f))
			}

			exceptions := renderFalco(t, env, `select(.kind == "PolicyException") | .metadata.name`)
			monitors := renderFalco(t, env, `select(.kind == "ServiceMonitor") | .metadata.name`)
			rules := renderFalco(t, env, `select(.kind == "PrometheusRule") | .metadata.name`)
			if env == "testbed" {
				assert.Empty(t, exceptions)
				assert.Empty(t, monitors)
				assert.Empty(t, rules)
				return
			}
			assert.Len(t, strings.Fields(exceptions), 1)
			assert.NotEmpty(t, renderFalco(t, env, `select(.kind == "PolicyException") | .metadata.annotations["homelab/reason"]`))
			assert.Empty(t, renderFalco(t, env, `select(.kind == "PolicyException") | .metadata.annotations["argocd.argoproj.io/sync-options"] // ""`),
				"its CRD comes from system/crds")
			assert.Len(t, strings.Fields(monitors), 1)
		})
	}
}

// Every accepted event says why, and an entry narrows its rule with an exception, never disables it
func TestFalcoAccepted(t *testing.T) {
	for _, file := range []string{"values.yaml", "values-local.yaml", "values-dev.yaml"} {
		raw, err := os.ReadFile(filepath.Join(repo.Root(), "system/falco", file))
		if os.IsNotExist(err) {
			continue
		}
		require.NoError(t, err)
		var values struct {
			Accepted            []map[string]any `yaml:"accepted"`
			AcceptedWorkstation []map[string]any `yaml:"acceptedWorkstation"`
		}
		require.NoError(t, yaml.Unmarshal(raw, &values))
		for i, entry := range append(values.Accepted, values.AcceptedWorkstation...) {
			for _, key := range []string{"rule", "name", "reason"} {
				assert.NotEmpty(t, entry[key], "%s: accepted[%d] has no %s", file, i, key)
			}
		}
	}

	// --set-json: a list, which --set-string cannot carry (render-chart passes it after the values files, and any --set
	// overrides them)
	fixture := `accepted=[{"rule": "Read sensitive file untrusted", "name": "fixture", "fields": ["k8s.ns.name", "proc.name"], "comps": ["=", "="], "values": [["fixture-ns", "cat"]], "reason": "a fixture"}]`
	rendered := renderFalco(t, "", `select(.kind == "ConfigMap" and .metadata.name == "falco-accepted-rules") | .data["zz-accepted.yaml"]`, "--set-json", fixture)
	var rules []struct {
		Rule       string            `yaml:"rule"`
		Exceptions []map[string]any  `yaml:"exceptions"`
		Override   map[string]string `yaml:"override"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(rendered), &rules), rendered)
	require.Len(t, rules, 1, rendered)
	assert.Equal(t, "Read sensitive file untrusted", rules[0].Rule)
	require.Len(t, rules[0].Exceptions, 1)
	assert.Equal(t, "fixture", rules[0].Exceptions[0]["name"])
	assert.Equal(t, []any{"k8s.ns.name", "proc.name"}, rules[0].Exceptions[0]["fields"])
	assert.Equal(t, map[string]string{"exceptions": "append"}, rules[0].Override)
	assert.Contains(t, rendered, "# a fixture")
	assert.NotContains(t, rendered, "enabled: false")

	// values-dev.yaml and values-local.yaml add to acceptedWorkstation only: an accepted of theirs would replace
	// production's list (Helm replaces lists)
	for _, file := range []string{"values-local.yaml", "values-dev.yaml"} {
		raw, err := os.ReadFile(filepath.Join(repo.Root(), "system/falco", file))
		if os.IsNotExist(err) {
			continue
		}
		require.NoError(t, err)
		var values map[string]any
		require.NoError(t, yaml.Unmarshal(raw, &values))
		assert.NotContains(t, values, "accepted", "%s: use acceptedWorkstation, accepted replaces production's", file)
	}

	// The real entries, rendered as Falco reads them: as many comps as fields, and each values tuple as long, an "in"
	// taking a list (the vendored Buildah entry's nested list)
	for _, env := range []string{"", "dev"} {
		rendered := renderFalco(t, env, `select(.kind == "ConfigMap" and .metadata.name == "falco-accepted-rules") | .data["zz-accepted.yaml"]`)
		var rules []struct {
			Exceptions []struct {
				Name   string `yaml:"name"`
				Fields []any  `yaml:"fields"`
				Comps  []any  `yaml:"comps"`
				Values []any  `yaml:"values"`
			} `yaml:"exceptions"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(rendered), &rules), rendered)
		for _, rule := range rules {
			for _, e := range rule.Exceptions {
				require.Len(t, e.Comps, len(e.Fields), "env=%q %s: comps", env, e.Name)
				require.NotEmpty(t, e.Values, "env=%q %s: values", env, e.Name)
				for _, tuple := range e.Values {
					values, ok := tuple.([]any)
					require.True(t, ok, "env=%q %s: a values entry is a list", env, e.Name)
					require.Len(t, values, len(e.Fields), "env=%q %s: one value per field", env, e.Name)
					for i, comp := range e.Comps {
						_, list := values[i].([]any)
						assert.Equal(t, comp == "in", list, "env=%q %s: field %v (%v) and its value %v", env, e.Name, e.Fields[i], comp, values[i])
					}
				}
			}
		}
	}
}

// Falco's events alert through Loki's ruler, grouped by rule and namespace: critical and above as critical, error as
// warning; Falco's own startup lines (not JSON) drop out, and events without a namespace (the sandbox's workstation)
// still alert
func TestFalcoLokiRules(t *testing.T) {
	rules := render.Loki(t, "", `select(.kind == "ConfigMap" and .metadata.name == "loki-audit-rules") | .data["falco-rules.yaml"]`)
	require.NotEmpty(t, rules, "no falco-rules.yaml in loki-audit-rules")
	file := filepath.Join(t.TempDir(), "falco-rules.yaml")
	require.NoError(t, os.WriteFile(file, []byte(rules), 0o600))
	for _, cmd := range [][]string{{"rules", "lint", file}, {"rules", "check", file}} {
		out, err := exec.Command("lokitool", cmd...).CombinedOutput()
		require.NoError(t, err, "lokitool %s: %s", cmd[1], out)
	}
	var parsed struct {
		Groups []struct {
			Rules []struct {
				Alert       string            `yaml:"alert"`
				Expr        string            `yaml:"expr"`
				Labels      map[string]string `yaml:"labels"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"rules"`
		} `yaml:"groups"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(rules), &parsed))
	want := map[string]struct{ severity, priority string }{
		"FalcoCriticalEvent": {"critical", `priority=~"Critical|Alert|Emergency"`},
		"FalcoErrorEvent":    {"warning", `priority="Error"`},
	}
	seen := map[string]bool{}
	for _, g := range parsed.Groups {
		for _, r := range g.Rules {
			w, ok := want[r.Alert]
			if !assert.True(t, ok, "unexpected alert %s", r.Alert) {
				continue
			}
			seen[r.Alert] = true
			assert.Equal(t, w.severity, r.Labels["severity"], r.Alert)
			assert.Equal(t, "falco", r.Labels["source"], r.Alert)
			for _, part := range []string{`{k8s_namespace_name="falco"}`, "| json", `__error__=""`, "by (rule, namespace)", w.priority} {
				assert.Contains(t, r.Expr, part, r.Alert)
			}
			assert.NotRegexp(t, `\|\s*(event_)?namespace\s*(!=|=~|!~|=)`, r.Expr, "%s filters the event's namespace", r.Alert)
			assert.NotEmpty(t, r.Annotations["summary"], r.Alert)
			assert.Contains(t, r.Annotations["description"], "docs/how-to/operate/runtime-detection.md", r.Alert)
		}
	}
	assert.Len(t, seen, len(want))
}

// A stopped, missing or blind Falco alerts from Prometheus: its DaemonSet short of a node, its scrape down or its event
// counter still, its drops rising
func TestFalcoPrometheusRules(t *testing.T) {
	raw := renderFalco(t, "", `select(.kind == "PrometheusRule") | .spec`)
	require.NotEmpty(t, raw, "no PrometheusRule")
	var spec struct {
		Groups []struct {
			Rules []struct {
				Alert  string            `yaml:"alert"`
				Expr   string            `yaml:"expr"`
				For    string            `yaml:"for"`
				Labels map[string]string `yaml:"labels"`
			} `yaml:"rules"`
		} `yaml:"groups"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(raw), &spec))
	rules := map[string]struct{ expr, forDuration, severity string }{}
	for _, g := range spec.Groups {
		for _, r := range g.Rules {
			rules[r.Alert] = struct{ expr, forDuration, severity string }{r.Expr, r.For, r.Labels["severity"]}
		}
	}
	require.Len(t, rules, 3, "%v", rules)
	notRunning := rules["FalcoNotRunning"]
	assert.Contains(t, notRunning.expr, "kube_daemonset_status_number_ready")
	assert.Contains(t, notRunning.expr, "kube_daemonset_status_desired_number_scheduled")
	assert.Contains(t, notRunning.expr, `daemonset="falco"`)
	assert.Equal(t, "10m", notRunning.forDuration)
	assert.Equal(t, "critical", notRunning.severity)
	stalled := rules["FalcoStalled"]
	assert.Contains(t, stalled.expr, "up{")
	assert.Contains(t, stalled.expr, "== 0")
	assert.Contains(t, stalled.expr, "increase(falcosecurity_scap_n_evts_total")
	assert.Equal(t, "critical", stalled.severity)
	dropped := rules["FalcoEventsDropped"]
	assert.Contains(t, dropped.expr, "increase(falcosecurity_scap_n_drops_total")
	assert.Equal(t, "warning", dropped.severity)
}

// FalcoEventsDropped fires on a share of the events Falco saw: production's first day dropped one of 60 million and
// alerted (fixtures/falco-rule-tests.yaml)
func TestFalcoDropRule(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	spec := renderFalco(t, "", `select(.kind == "PrometheusRule" and .metadata.name == "falco") | .spec`)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(spec), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/falco-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}
