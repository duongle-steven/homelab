package offline

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/duongle-steven/homelab/test/internal/testenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// LAN DNS (docs/superpowers/specs/2026-11-28-lan-dns-design.md): Blocky answers the LAN apps' names, and only those

// blockyLANHosts reads system/blocky/values.yaml's lanHosts (under app-template: its ConfigMap holds the config), sorted
func blockyLANHosts(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("yq", "-o=json", `."app-template".blocky.lanHosts`, repo.Root()+"/system/blocky/values.yaml").Output()
	require.NoError(t, err)
	var hosts []string
	require.NoError(t, json.Unmarshal(out, &hosts))
	sort.Strings(hosts)
	return hosts
}

// routeHosts collects, from a directory of renders, the first labels of the hosts served on each Gateway of
// istio-system: HTTPRoutes and TCPRoutes, and Kanidm's route, which kaniop makes from the Kanidm resource's gateway
func routeHosts(t *testing.T, dir, domain string) map[string][]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	require.NoError(t, err)
	seen := map[string]map[string]bool{}
	for _, file := range files {
		out, err := exec.Command("yq", "-o=json", "-I=0", `select(.kind == "HTTPRoute" or .kind == "TCPRoute") | {"hosts": .spec.hostnames, "parents": [.spec.parentRefs[] | select((.namespace // "") == "istio-system") | .name]},
			select(.kind == "Kanidm") | {"hosts": [.spec.domain], "parents": [(.spec.gateway.parentRefs // [])[] | .name]}`, file).Output()
		require.NoError(t, err, file)
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line == "" {
				continue
			}
			var r struct{ Hosts, Parents []string }
			require.NoError(t, json.Unmarshal([]byte(line), &r), line)
			for _, gateway := range r.Parents {
				for _, host := range r.Hosts {
					if seen[gateway] == nil {
						seen[gateway] = map[string]bool{}
					}
					label, ok := strings.CutSuffix(host, "."+domain)
					require.True(t, ok, "%s: host %s is not under %s", file, host, domain)
					seen[gateway][label] = true
				}
			}
		}
	}
	hosts := map[string][]string{}
	for gateway, labels := range seen {
		for label := range labels {
			hosts[gateway] = append(hosts[gateway], label)
		}
		sort.Strings(hosts[gateway])
	}
	return hosts
}

func productionConfig(t *testing.T) testenv.Config {
	t.Helper()
	raw, err := exec.Command("cat", repo.Root()+"/infra/production/cluster/config.json").Output()
	require.NoError(t, err)
	var config testenv.Config
	require.NoError(t, json.Unmarshal(raw, &config))
	return config
}

// Every name served on the LAN Gateway is in Blocky's list, and nothing else: a public app's name answered with the
// LAN Gateway's address would break it for every LAN and tailnet client
func TestBlockyLANHosts(t *testing.T) {
	t.Parallel()
	config := productionConfig(t)
	hosts := routeHosts(t, renderAll(t, "prod"), config.Domain)
	require.NotEmpty(t, hosts["gateway"])
	require.NotEmpty(t, hosts["public"])
	assert.Contains(t, hosts["gateway"], "auth", "Kanidm's route is found")
	assert.Equal(t, hosts["gateway"], blockyLANHosts(t),
		"the hosts on Gateway gateway: add a new LAN app's host to system/blocky/values.yaml's app-template.blocky.lanHosts")
	for _, public := range hosts["public"] {
		assert.NotContains(t, blockyLANHosts(t), public, "a public app's name goes upstream")
		// customDNS answers every name below a mapped one too: a public host under a LAN host would get the LAN
		// Gateway's address (the LAN DNS review)
		for _, lan := range blockyLANHosts(t) {
			assert.False(t, strings.HasSuffix(public, "."+lan), "public host %s is under LAN host %s, which Blocky answers", public, lan)
		}
	}
}

// blockyConfig renders system/blocky for env and parses Blocky's config.yml
func blockyConfig(t *testing.T, env string) map[string]any {
	t.Helper()
	raw := render.Yq(t, "system/blocky", env, `select(.kind == "ConfigMap" and .metadata.name == "blocky") | .data["config.yml"]`)
	require.NotEmpty(t, raw, "env=%q", env)
	var config map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(raw), &config))
	return config
}

func TestBlockyRender(t *testing.T) {
	prod := productionConfig(t)
	for env, want := range map[string]struct {
		domain, answer, vip, replicas string
	}{
		"":    {prod.Domain, prod.ServiceVIPs.Gateway, prod.ServiceVIPs.DNS, "2"},
		"dev": {"127-0-0-1.nip.io", "127.0.0.2", "", "1"},
	} {
		t.Run("env="+env, func(t *testing.T) {
			config := blockyConfig(t, env)
			q := func(expr string) string { return render.Yq(t, "system/blocky", env, expr) }

			custom := config["customDNS"].(map[string]any)
			assert.Equal(t, true, custom["filterUnmappedTypes"])
			mapping := custom["mapping"].(map[string]any)
			var names []string
			for name, address := range mapping {
				names = append(names, name)
				assert.Equal(t, want.answer, address, name)
			}
			var expected []string
			for _, label := range blockyLANHosts(t) {
				expected = append(expected, label+"."+want.domain)
			}
			assert.ElementsMatch(t, expected, names)

			upstreams := config["upstreams"].(map[string]any)
			assert.Equal(t, "parallel_best", upstreams["strategy"])
			groups := upstreams["groups"].(map[string]any)
			require.Contains(t, groups, "default")
			for _, upstream := range groups["default"].([]any) {
				u := upstream.(string)
				assert.True(t, strings.HasPrefix(u, "tcp-tls:") || strings.HasPrefix(u, "https://"),
					"no plain DNS leaves the house: %s", u)
			}
			assert.NotEmpty(t, groups["default"])
			if log, ok := config["queryLog"].(map[string]any); ok {
				assert.Equal(t, "none", log["type"], "no query log")
			} else {
				t.Error("queryLog.type none must be explicit: an empty type logs every query to the console")
			}
			ports := config["ports"].(map[string]any)
			assert.EqualValues(t, 5353, ports["dns"])
			assert.EqualValues(t, 4000, ports["http"])

			blocking := config["blocking"].(map[string]any)
			deny := blocking["denylists"].(map[string]any)
			allow, _ := blocking["allowlists"].(map[string]any)
			lists, _ := json.Marshal(deny)
			if env == "" {
				assert.Contains(t, string(lists), "hagezi/dns-blocklists")
				assert.Contains(t, string(lists), "pro.txt")
			} else {
				assert.Contains(t, string(lists), "blocked.homelab.test")
				assert.NotContains(t, string(lists), "hagezi")
				allowed, _ := json.Marshal(allow)
				assert.Contains(t, string(allowed), "allowed.blocked.homelab.test")
			}

			assert.Equal(t, want.replicas, q(`select(.kind == "Deployment") | .spec.replicas`))
			if env == "" {
				assert.Equal(t, "kubernetes.io/hostname", q(`select(.kind == "Deployment") | .spec.template.spec.affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution[0].topologyKey`))
				assert.Equal(t, "1", q(`select(.kind == "PodDisruptionBudget") | .spec.maxUnavailable`))
			}
			pod := `select(.kind == "Deployment") | .spec.template`
			assert.Equal(t, "none", q(pod+` | .metadata.labels["istio.io/dataplane-mode"]`))
			assert.Equal(t, "true", q(pod+` | .spec.securityContext.runAsNonRoot`))
			assert.Equal(t, "RuntimeDefault", q(pod+` | .spec.securityContext.seccompProfile.type`))
			assert.Equal(t, "false", q(pod+` | .spec.containers[0].securityContext.allowPrivilegeEscalation`))
			assert.Equal(t, "ALL", q(pod+` | .spec.containers[0].securityContext.capabilities.drop[0]`))

			// Only DNS on the VIP: Blocky's HTTP API can switch blocking off
			svc := `select(.kind == "Service" and .spec.type == "LoadBalancer")`
			assert.Equal(t, "53\n53", q(svc+` | .spec.ports[].port`))
			assert.ElementsMatch(t, []string{"UDP", "TCP"}, strings.Split(q(svc+` | .spec.ports[].protocol`), "\n"))
			// kube-vip serves the VIP; without one (the sandbox) ServiceLB serves it on the node, and ServiceLB skips a
			// Service with a class
			if want.vip == "" {
				assert.Equal(t, "null", q(svc+` | .spec.loadBalancerClass`))
			} else {
				require.Regexp(t, `^192\.168\.`, want.vip)
				assert.Equal(t, "kube-vip.io/kube-vip-class", q(svc+` | .spec.loadBalancerClass`))
				assert.Equal(t, want.vip, q(svc+` | .metadata.annotations["kube-vip.io/loadbalancerIPs"]`))
			}

			policy := `select(.kind == "NetworkPolicy" and .metadata.name == "blocky")`
			assert.Equal(t, "5353\n5353", q(policy+` | .spec.ingress[] | select(.from == null) | .ports[].port`))
			assert.Equal(t, "4000", q(policy+` | .spec.ingress[] | select(.from != null) | .ports[].port`))
			assert.Equal(t, "monitoring-system", q(policy+` | .spec.ingress[] | select(.from != null) | .from[0].namespaceSelector.matchLabels["kubernetes.io/metadata.name"]`))
			assert.Equal(t, "prometheus", q(policy+` | .spec.ingress[] | select(.from != null) | .from[0].podSelector.matchLabels["app.kubernetes.io/name"]`), "Prometheus only: Blocky's API can switch blocking off")
		})
	}
}

// Blocky's alerts (system/blocky/templates/prometheus-rule.yaml): no replica answering, one lost, a blocklist that
// never loaded or stopped refreshing; and its dashboard, where Grafana's sidecar reads (monitoring-system)
func TestBlockyRules(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		rules := func(expr string) string {
			return render.Yq(t, "system/blocky", env,
				`select(.kind == "PrometheusRule" and .metadata.name == "blocky") | .spec.groups[].rules[] | `+expr)
		}
		assert.Equal(t, "BlockyDown\nBlockyDegraded\nBlockyBlocklistEmpty", rules(".alert"), "env=%q", env)
		assert.Equal(t, "5m\n15m\n30m", rules(".for"))
		assert.Equal(t, "warning\nwarning\nwarning", rules(".labels.severity"))
		assert.Contains(t, rules(`select(.alert == "BlockyDown") | .expr`), `up{job="blocky"`)
		assert.Contains(t, rules(`select(.alert == "BlockyDegraded") | .expr`), `kube_deployment_spec_replicas{namespace="blocky"`)
		empty := rules(`select(.alert == "BlockyBlocklistEmpty") | .expr`)
		assert.Contains(t, empty, "blocky_denylist_cache_entries")
		assert.Contains(t, empty, "blocky_last_list_group_refresh_timestamp_seconds")
		assert.Contains(t, empty, "172800", "a refresh older than two days")
		for _, alert := range []string{"BlockyDown", "BlockyDegraded", "BlockyBlocklistEmpty"} {
			assert.NotEmpty(t, rules(`select(.alert == "`+alert+`") | .annotations.description`), alert)
		}
		// Prometheus scrapes the HTTP port of the in-cluster Service blocky, so its job is blocky
		assert.Equal(t, "http", render.Yq(t, "system/blocky", env, `select(.kind == "ServiceMonitor") | .spec.endpoints[0].port`))
		assert.Equal(t, "4000", render.Yq(t, "system/blocky", env, `select(.kind == "Service" and .metadata.name == "blocky") | .spec.ports[0].port`))
	}
	dir := t.TempDir()
	spec := render.Yq(t, "system/blocky", "", `select(.kind == "PrometheusRule" and .metadata.name == "blocky") | .spec`)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(spec), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/blocky-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)

	dashboard := render.Yq(t, "system/monitoring-system", "", `select(.kind == "ConfigMap" and .metadata.name == "blocky-dashboard") | .data["blocky.json"]`)
	require.NotEmpty(t, dashboard)
	assert.Equal(t, "1", render.Yq(t, "system/monitoring-system", "", `select(.kind == "ConfigMap" and .metadata.name == "blocky-dashboard") | .metadata.labels.grafana_dashboard`))
	var d struct {
		UID    string
		Panels []struct {
			Datasource struct{ UID string }
			Targets    []struct{ Expr string }
		}
	}
	require.NoError(t, json.Unmarshal([]byte(dashboard), &d))
	assert.Equal(t, "blocky", d.UID)
	require.NotEmpty(t, d.Panels)
	for _, p := range d.Panels {
		assert.Equal(t, "prometheus", p.Datasource.UID)
		for _, target := range p.Targets {
			assert.Contains(t, target.Expr, `namespace="blocky"`)
		}
	}
}

// No LAN name reaches public DNS (external-dns reads only Gateway public), and the tailnet reaches Blocky (tailscale
// advertises its VIP beside the Gateway's)
func TestLANNamesStayPrivate(t *testing.T) {
	args := render.Yq(t, "system/external-dns", "", `select(.kind == "Deployment") | .spec.template.spec.containers[0].args[]`)
	assert.Contains(t, strings.Split(args, "\n"), "--gateway-name=public")
	assert.Contains(t, strings.Split(args, "\n"), "--gateway-namespace=istio-system")

	routes := func(env string) string {
		return render.Yq(t, "apps/tailscale.yaml", env, `select(.kind == "Deployment") | .spec.template.spec.containers[0].env[] | select(.name == "TS_ROUTES") | .value`)
	}
	assert.Equal(t, "192.168.0.2/32,192.168.0.4/32", routes(""))
	assert.Equal(t, "", routes("dev"))
}

// blockyUpstreams renders Blocky's production config with extra helm arguments and returns its upstreams and bootstrap
func blockyUpstreams(t *testing.T, args ...string) (upstreams, bootstrap []string) {
	t.Helper()
	cmd := exec.Command("bash", "-o", "pipefail", "-c",
		`scripts/render-chart system/blocky prod "$@" | yq 'select(.kind == "ConfigMap" and .metadata.name == "blocky") | .data["config.yml"]'`, "render")
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = repo.Root()
	out, err := cmd.Output()
	require.NoError(t, err)
	var config struct {
		Upstreams struct {
			Groups map[string][]string `yaml:"groups"`
		} `yaml:"upstreams"`
		Bootstrap []string `yaml:"bootstrapDns"`
	}
	require.NoError(t, yaml.Unmarshal(out, &config))
	return config.Upstreams.Groups["default"], config.Bootstrap
}

// Blocky follows network.dns_over_tls (docs/superpowers/specs/2026-12-17-portability-design.md): without strict it
// drops its DoT upstreams and bootstraps over DoH, so a network blocking TCP 853 still resolves
func TestBlockyDNSOverTLS(t *testing.T) {
	upstreams, bootstrap := blockyUpstreams(t)
	assert.Contains(t, upstreams, "tcp-tls:9.9.9.9:853#dns.quad9.net", "strict keeps DoT")
	assert.Equal(t, []string{"tcp-tls:9.9.9.9:853#dns.quad9.net", "tcp-tls:1.1.1.2:853#security.cloudflare-dns.com"}, bootstrap)
	for _, mode := range []string{"opportunistic", "off"} {
		upstreams, bootstrap := blockyUpstreams(t, "--set-string", "global.dnsOverTls="+mode)
		require.NotEmpty(t, upstreams, mode)
		require.NotEmpty(t, bootstrap, mode)
		for _, u := range append(upstreams, bootstrap...) {
			assert.True(t, strings.HasPrefix(u, "https://"), "%s: %s is not DoH", mode, u)
		}
	}
}
