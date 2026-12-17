package offline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/render"
	amtemplate "github.com/prometheus/alertmanager/template"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// The notification text both paths send (system/monitoring-system/templates/alertmanager-templates.yaml), executed by
// Alertmanager's own template package: it counts only the firing alerts, lists those resolved since apart, shows the
// start time in the environment's time zone, and stays under ntfy's 4096 bytes (attachments are off, so ntfy refuses a
// longer message and the phone gets nothing) whatever the group
func TestAlertmanagerTemplates(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	text := render.Yq(t, "system/monitoring-system", "",
		`select(.kind == "ConfigMap" and .metadata.name == "alertmanager-templates") | .data["homelab.tmpl"]`)
	require.NotEmpty(t, text)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "homelab.tmpl"), []byte(text), 0o600))
	tmpl, err := amtemplate.FromGlobs([]string{filepath.Join(dir, "*.tmpl")})
	require.NoError(t, err)
	exec := func(name string, data *amtemplate.Data) string {
		t.Helper()
		out, err := tmpl.ExecuteTextString(`{{ template "`+name+`" . }}`, data)
		require.NoError(t, err)
		return out
	}

	start := time.Date(2026, 12, 11, 18, 56, 0, 0, time.UTC) // 01:56 the next day in Ho Chi Minh City
	alert := func(status, pod, summary, description string) amtemplate.Alert {
		a := amtemplate.Alert{
			Status:      status,
			Labels:      amtemplate.KV{"alertname": "KubePodCrashLooping", "severity": "warning", "namespace": "rook-ceph", "pod": pod},
			Annotations: amtemplate.KV{"summary": summary, "description": description},
			StartsAt:    start,
		}
		if status == "resolved" {
			a.EndsAt = start.Add(time.Hour)
		}
		return a
	}
	group := func(alerts ...amtemplate.Alert) *amtemplate.Data {
		status := "resolved"
		for _, a := range alerts {
			if a.Status == "firing" {
				status = "firing"
			}
		}
		return &amtemplate.Data{
			Status:            status,
			Alerts:            alerts,
			GroupLabels:       amtemplate.KV{"alertname": "KubePodCrashLooping", "namespace": "rook-ceph"},
			CommonLabels:      amtemplate.KV{"alertname": "KubePodCrashLooping", "severity": "warning", "namespace": "rook-ceph"},
			CommonAnnotations: amtemplate.KV{"runbook_url": "https://runbooks.example/kubepodcrashlooping"},
		}
	}

	t.Run("one firing alert", func(t *testing.T) {
		data := group(alert("firing", "osd-1", "Pod is crash looping.", "Pod rook-ceph/osd-1 is in waiting state."))
		assert.Equal(t, "🔥 [FIRING:1] KubePodCrashLooping · warning · rook-ceph", exec("homelab.title", data))
		assert.Equal(t, "3", exec("homelab.priority", data))
		body := exec("homelab.text", data)
		assert.Contains(t, body, "• Pod is crash looping. · alerting since 01:56 12/12\n  Pod rook-ceph/osd-1 is in waiting state.\n")
		assert.Contains(t, body, "📖 Runbook:\u00a0https://runbooks.example/kubepodcrashlooping\n")
		assert.Contains(t, body, "📊 Grafana:\u00a0https://grafana.")
	})

	t.Run("a group with a resolved alert counts only the firing one", func(t *testing.T) {
		data := group(
			alert("firing", "osd-1", "Pod osd-1 is crash looping.", "osd-1 waits."),
			alert("resolved", "mgr-a", "Pod mgr-a is crash looping.", "mgr-a waits."),
		)
		assert.Equal(t, "🔥 [FIRING:1] KubePodCrashLooping · warning · rook-ceph", exec("homelab.title", data))
		body := exec("homelab.text", data)
		assert.Contains(t, body, "• Pod osd-1 is crash looping.")
		assert.Contains(t, body, "Resolved:\u00a0\n✓ Pod mgr-a is crash looping. · alerted 01:56 12/12 → 02:56 12/12\n")
		assert.NotContains(t, body, "mgr-a waits.", "a resolved alert shows its summary only")
	})

	t.Run("all resolved", func(t *testing.T) {
		data := group(alert("resolved", "osd-1", "Pod osd-1 is crash looping.", "osd-1 waits."))
		assert.Equal(t, "✅ [RESOLVED] KubePodCrashLooping · rook-ceph", exec("homelab.title", data))
		assert.Equal(t, "2", exec("homelab.priority", data))
		body := exec("homelab.text", data)
		assert.Equal(t, "✓ Pod osd-1 is crash looping. · alerted 01:56 12/12 → 02:56 12/12", strings.TrimSpace(body))
	})

	// A rule that knows how long its condition has held gives the seconds in the annotation duration: a Prometheus
	// restart or a lost series starts its `for` again, so StartsAt says when it alerted, not when it began
	t.Run("a known duration replaces the start", func(t *testing.T) {
		for seconds, shown := range map[string]string{
			"198000":   "2d 7h",
			"201599.7": "2d 7h",
			"86400":    "1d",
			"18000":    "5h",
			"200":      "3m 20s",
			"45":       "45s",
			"1209600":  "14d",
		} {
			firing := alert("firing", "osd-1", "Argo CD's auto-sync is off for jellyfin", "d")
			firing.Annotations["duration"] = seconds
			assert.Contains(t, exec("homelab.text", group(firing)), "• Argo CD's auto-sync is off for jellyfin · for "+shown+"\n", seconds)
			resolved := alert("resolved", "osd-1", "Argo CD's auto-sync is off for jellyfin", "d")
			resolved.Annotations["duration"] = seconds
			assert.Equal(t, "✓ Argo CD's auto-sync is off for jellyfin · lasted "+shown, strings.TrimSpace(exec("homelab.text", group(resolved))), seconds)
		}
	})

	t.Run("critical rings", func(t *testing.T) {
		data := group(alert("firing", "osd-1", "s", "d"))
		data.CommonLabels["severity"] = "critical"
		assert.Equal(t, "5", exec("homelab.priority", data))
	})

	// PolicyReportFail's annotations are among the longest (about 110 and 400 characters): a namespace with many
	// failing owners and rules, firing and resolved, still fits in one ntfy message
	t.Run("a large group fits ntfy", func(t *testing.T) {
		summary := strings.Repeat("s", 300)
		description := strings.Repeat("d", 400)
		var alerts []amtemplate.Alert
		for i := range 30 {
			status := "firing"
			if i%2 == 1 {
				status = "resolved"
			}
			alerts = append(alerts, alert(status, "p", summary, description))
		}
		data := group(alerts...)
		message := exec("homelab.message", data)
		assert.Less(t, len(message), 4000, "ntfy refuses a message over 4096 bytes")
		assert.Contains(t, message, "… 15 firing in all:\u00a0see Grafana")
		assert.Contains(t, message, "… 15 resolved in all")
		assert.Contains(t, message, strings.Repeat("s", 157)+"…")
		assert.NotContains(t, message, strings.Repeat("s", 158))
	})
}

// Alertmanager parses each rendered payload value as YAML and sends what it decodes (template.DeepCopyWithTemplate,
// still in v0.35.1): a text holding "word: " became a map, ntfy refused the body as invalid JSON and the alert reached
// Telegram only (Falco's "Falco: <rule> in <namespace>", 2026-12-17). Every value of ntfy's payload stays a string
func TestNtfyPayloadStaysText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	text := render.Yq(t, "system/monitoring-system", "",
		`select(.kind == "ConfigMap" and .metadata.name == "alertmanager-templates") | .data["homelab.tmpl"]`)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "homelab.tmpl"), []byte(text), 0o600))
	tmpl, err := amtemplate.FromGlobs([]string{filepath.Join(dir, "*.tmpl")})
	require.NoError(t, err)
	config := render.Yq(t, "system/monitoring-system", "",
		`select(.kind == "Secret" and .metadata.name == "alertmanager-monitoring-system-kube-pro-alertmanager") | .data["alertmanager.yaml"] | @base64d`)
	var am struct {
		Receivers []struct {
			Name           string `yaml:"name"`
			WebhookConfigs []struct {
				Payload map[string]any `yaml:"payload"`
			} `yaml:"webhook_configs"`
		} `yaml:"receivers"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(config), &am))
	var payload map[string]any
	for _, r := range am.Receivers {
		if r.Name == "ntfy" {
			payload = r.WebhookConfigs[0].Payload
		}
	}
	require.NotNil(t, payload, "receiver ntfy's payload")

	start := time.Date(2026, 12, 17, 22, 20, 0, 0, time.UTC)
	firing := amtemplate.Alert{
		Status: "firing",
		Labels: amtemplate.KV{"alertname": "FalcoCriticalEvent", "severity": "critical", "namespace": "renovate"},
		Annotations: amtemplate.KV{
			"summary":     "Falco: Drop and execute new binary in container in renovate",
			"description": `Find out who did it and why; accept it in system/falco/values.yaml with its reason only if it is expected (docs/how-to/operate/runtime-detection.md). Explore (Loki): {k8s_namespace_name="falco"} |= "Drop and execute new binary in container"`,
		},
		StartsAt: start,
	}
	resolved := firing
	resolved.Status, resolved.EndsAt = "resolved", start.Add(5*time.Minute)
	resolved.Labels = amtemplate.KV{"alertname": "CephMonDown", "severity": "warning"}
	resolved.Annotations = amtemplate.KV{"summary": "key: value"}
	for _, alerts := range [][]amtemplate.Alert{{firing}, {firing, resolved}, {resolved}} {
		status := "firing"
		if alerts[0].Status == "resolved" {
			status = "resolved"
		}
		data := &amtemplate.Data{Status: status, Alerts: alerts, CommonLabels: alerts[0].Labels, CommonAnnotations: amtemplate.KV{}, GroupLabels: amtemplate.KV{}}
		var tmplErr error
		rendered, err := amtemplate.DeepCopyWithTemplate(payload, func(s string) (string, error) {
			out, err := tmpl.ExecuteTextString(s, data)
			if err != nil {
				tmplErr = err
			}
			return out, err
		})
		require.NoError(t, err)
		require.NoError(t, tmplErr)
		values := rendered.(map[string]any)
		for _, key := range []string{"title", "message"} {
			assert.IsType(t, "", values[key], "%s of %v", key, alerts)
		}
		assert.NotEmpty(t, values["message"])
	}
}
