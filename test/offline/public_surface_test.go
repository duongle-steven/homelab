package offline

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/duongle-steven/homelab/test/internal/testenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	renderAllMu   sync.Mutex
	renderAllDirs = map[string]string{}
)

// TestMain removes renderAll's directories once every test of the package ran
func TestMain(m *testing.M) {
	code := m.Run()
	for _, dir := range renderAllDirs {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}

// renderAll renders every component and app file for env (scripts/render-all, once per env: it takes a while) into a
// directory of <kind>_<name>.yaml files the tests share
func renderAll(t *testing.T, env string) string {
	t.Helper()
	renderAllMu.Lock()
	defer renderAllMu.Unlock()
	if dir, ok := renderAllDirs[env]; ok {
		return dir
	}
	dir, err := os.MkdirTemp("", "render-all-"+env+"-")
	require.NoError(t, err)
	cmd := exec.Command("scripts/render-all", env, dir)
	cmd.Dir = repo.Root()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	renderAllDirs[env] = dir
	return dir
}

// renderedRoute is what the public allow-list checks of a rendered HTTPRoute
type renderedRoute struct {
	Namespace, Name, Gateway string
	Hostnames                []string
	Proxied                  bool
	// The headers each rule's ResponseHeaderModifier sets, one list per rule
	RuleHeaders [][]string
}

// publicHeaders are the security headers every rule of a public route sets (the public scan's
// http-missing-security-headers, 2026-12-12); HSTS is Cloudflare's, a CSP each app's own
var publicHeaders = []string{"X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options"}

// publicMap reads system/istio-system/values.yaml's public: namespace -> its public hosts' first labels
func publicMap(t *testing.T) map[string][]string {
	t.Helper()
	out, err := exec.Command("yq", "-o=json", ".public", repo.Root()+"/system/istio-system/values.yaml").Output()
	require.NoError(t, err)
	var public map[string][]string
	require.NoError(t, json.Unmarshal(out, &public))
	require.NotEmpty(t, public, "system/istio-system/values.yaml has no public map")
	return public
}

// publicRouteProblems names each route on Gateway public that the map does not allow: from a namespace off the map,
// with a host the map does not list for its namespace, or not proxied by Cloudflare (a DNS-only Tunnel host does not
// work, and skips the WAF and the rate limit), or with a rule that does not set publicHeaders. Routes on other Gateways
// are not its business.
func publicRouteProblems(routes []renderedRoute, public map[string][]string, domain string) []string {
	var problems []string
	for _, r := range routes {
		if r.Gateway != "public" {
			continue
		}
		id := r.Namespace + "/HTTPRoute/" + r.Name
		labels, ok := public[r.Namespace]
		if !ok {
			problems = append(problems, id+": its namespace is not in system/istio-system's public map")
			continue
		}
		// A route without hostnames takes the listener's *.<domain>: every host under the domain
		if len(r.Hostnames) == 0 {
			problems = append(problems, id+": no hostnames, so it serves every host of the listener")
		}
		for _, host := range r.Hostnames {
			allowed := false
			for _, label := range labels {
				allowed = allowed || host == label+"."+domain
			}
			if !allowed {
				problems = append(problems, id+": host "+host+" is not in the public map for "+r.Namespace)
			}
		}
		if !r.Proxied {
			problems = append(problems, id+": no external-dns.kubernetes.io/cloudflare-proxied: \"true\"")
		}
		if len(r.RuleHeaders) == 0 {
			problems = append(problems, id+": no rule to set the security headers on")
		}
		for i, set := range r.RuleHeaders {
			for _, header := range publicHeaders {
				found := false
				for _, name := range set {
					found = found || strings.EqualFold(name, header)
				}
				if !found {
					problems = append(problems, fmt.Sprintf("%s: rule %d sets no %s (a ResponseHeaderModifier filter)", id, i, header))
				}
			}
		}
	}
	return problems
}

func TestPublicRoutes(t *testing.T) {
	public := map[string][]string{"blog": {"www"}, "matrix": {"chat"}}
	secure := [][]string{publicHeaders}
	cases := map[string]struct {
		routes []renderedRoute
		want   int
	}{
		"all fine":                              {[]renderedRoute{{"blog", "blog", "public", []string{"www.example.org"}, true, secure}}, 0},
		"namespace off the map":                 {[]renderedRoute{{"argocd", "argocd", "public", []string{"argocd.example.org"}, true, secure}}, 1},
		"listed namespace, unlisted host":       {[]renderedRoute{{"matrix", "admin", "public", []string{"admin.example.org"}, true, secure}}, 1},
		"not proxied":                           {[]renderedRoute{{"blog", "blog", "public", []string{"www.example.org"}, false, secure}}, 1},
		"listed namespace on the LAN Gateway":   {[]renderedRoute{{"matrix", "dendrite", "gateway", []string{"matrix.example.org"}, false, nil}}, 0},
		"no hostname on public":                 {[]renderedRoute{{"blog", "any", "public", nil, true, secure}}, 1},
		"unlisted namespace on the LAN Gateway": {[]renderedRoute{{"argocd", "argocd", "gateway", []string{"argocd.example.org"}, false, nil}}, 0},
		"no security headers":                   {[]renderedRoute{{"blog", "blog", "public", []string{"www.example.org"}, true, nil}}, 1},
		"one header missing in one rule":        {[]renderedRoute{{"blog", "blog", "public", []string{"www.example.org"}, true, [][]string{publicHeaders, {"x-content-type-options", "referrer-policy"}}}}, 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			problems := publicRouteProblems(c.routes, public, "example.org")
			assert.Len(t, problems, c.want, "%v", problems)
		})
	}
	off := publicRouteProblems([]renderedRoute{{"argocd", "argocd", "public", []string{"argocd.example.org"}, true, secure}}, public, "example.org")
	require.Len(t, off, 1)
	assert.Contains(t, off[0], "argocd/HTTPRoute/argocd")

	t.Run("the repository", func(t *testing.T) {
		public := publicMap(t)
		raw, err := os.ReadFile(repo.Root() + "/infra/production/cluster/config.json")
		require.NoError(t, err)
		var config testenv.Config
		require.NoError(t, json.Unmarshal(raw, &config))
		require.NotEmpty(t, config.Domain)

		files, err := filepath.Glob(filepath.Join(renderAll(t, "prod"), "*.yaml"))
		require.NoError(t, err)
		var routes []renderedRoute
		for _, file := range files {
			out, err := exec.Command("yq", "-o=json", "-I=0", `select(.kind == "HTTPRoute") | {"ns": .metadata.namespace, "name": .metadata.name, "hosts": .spec.hostnames, "proxied": .metadata.annotations["external-dns.kubernetes.io/cloudflare-proxied"], "parents": [.spec.parentRefs[] | select((.namespace // "") == "istio-system") | .name], "headers": [.spec.rules[] | [.filters[]? | select(.type == "ResponseHeaderModifier") | .responseHeaderModifier.set[]?.name]]}`, file).Output()
			require.NoError(t, err, file)
			// Components render without a namespace: Argo CD puts them in the one named after their directory
			fallback := strings.TrimSuffix(filepath.Base(file), ".yaml")
			fallback = fallback[strings.LastIndex(fallback, "_")+1:]
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if line == "" {
					continue
				}
				var r struct {
					NS, Name, Proxied string
					Hosts, Parents    []string
					Headers           [][]string
				}
				require.NoError(t, json.Unmarshal([]byte(line), &r), line)
				if r.NS == "" {
					r.NS = fallback
				}
				for _, parent := range r.Parents {
					routes = append(routes, renderedRoute{r.NS, r.Name, parent, r.Hosts, r.Proxied == "true", r.Headers})
				}
			}
		}
		assert.NotEmpty(t, publicRouteProblems([]renderedRoute{{"argocd", "x", "public", nil, false, nil}}, public, config.Domain), "the check sees an unlisted route")
		assert.Empty(t, publicRouteProblems(routes, public, config.Domain))

		var listed int
		for _, r := range routes {
			if r.Gateway == "public" {
				listed++
			}
		}
		assert.GreaterOrEqual(t, listed, len(public), "every namespace of the map has a route on public")

		keys := make([]string, 0, len(public))
		for ns := range public {
			keys = append(keys, ns)
		}
		sort.Strings(keys)
		selector := render.Yq(t, "system/istio-system", "", `select(.kind == "Gateway" and .metadata.name == "public") | .spec.listeners[] | select(.name == "https") | .allowedRoutes.namespaces | tojson`)
		var namespaces struct {
			From     string
			Selector struct {
				MatchExpressions []struct {
					Key, Operator string
					Values        []string
				} `json:"matchExpressions"`
			}
		}
		require.NoError(t, json.Unmarshal([]byte(selector), &namespaces), selector)
		assert.Equal(t, "Selector", namespaces.From)
		require.Len(t, namespaces.Selector.MatchExpressions, 1)
		expr := namespaces.Selector.MatchExpressions[0]
		assert.Equal(t, "kubernetes.io/metadata.name", expr.Key)
		assert.Equal(t, "In", expr.Operator)
		assert.Equal(t, keys, expr.Values)
	})
}
