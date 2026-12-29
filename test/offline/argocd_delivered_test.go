package offline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/duongle-steven/homelab/test/internal/repo"
	sprig "github.com/go-task/slim-sprig/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// argoTemplate evaluates one of an ApplicationSet's goTemplate strings for a generated app, as Argo CD does (sprig)
func argoTemplate(t *testing.T, s string, params map[string]any) string {
	t.Helper()
	tmpl, err := template.New("").Funcs(sprig.TxtFuncMap()).Option("missingkey=error").Parse(s)
	require.NoError(t, err, s)
	var b strings.Builder
	require.NoError(t, tmpl.Execute(&b, params), s)
	return b.String()
}

// docs/superpowers/specs/2026-11-18-app-delivery-design.md: an app on the app road reads its version from Forgejo's
// ops/releases after its own file (missing before the first promotion), Kargo may sync it, and its namespace is a
// Kargo project's; every other app reads nothing more and needs no Forgejo
func TestDeliveredAppsReadReleases(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		appset := renderVelero(t, "system/argocd", env, `select(.kind == "ApplicationSet" and .metadata.name == "apps") | .spec`)
		var spec struct {
			TemplatePatch string `yaml:"templatePatch"`
			Template      struct {
				Spec struct {
					Sources []struct {
						RepoURL        string `yaml:"repoURL"`
						TargetRevision string `yaml:"targetRevision"`
						Ref            string `yaml:"ref"`
						Helm           struct {
							ValueFiles              []string `yaml:"valueFiles"`
							IgnoreMissingValueFiles bool     `yaml:"ignoreMissingValueFiles"`
						} `yaml:"helm"`
					} `yaml:"sources"`
				} `yaml:"spec"`
			} `yaml:"template"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(appset), &spec))
		var releases, chart = -1, -1
		for i, s := range spec.Template.Spec.Sources {
			switch {
			case s.Ref == "releases":
				releases = i
			case len(s.Helm.ValueFiles) > 0:
				chart = i
			}
		}
		require.NotEqual(t, -1, releases, "env=%s: no releases source", env)
		require.NotEqual(t, -1, chart, "env=%s", env)
		assert.True(t, spec.Template.Spec.Sources[chart].Helm.IgnoreMissingValueFiles, env)

		for _, c := range []struct {
			file, dir string
			delivered bool
		}{{"blog.yaml", "apps", true}, {"football-club.yaml", "apps", true}, {"glance.yaml", "apps", false}, {"delivery-test.yaml", "test/fixtures/apps", true}} {
			params := map[string]any{
				"path":     map[string]any{"filename": c.file, "path": c.dir},
				"metadata": map[string]any{"annotations": map[string]any{"repository": "https://github.com/x/homelab", "revision": "abc"}},
			}
			app := strings.TrimSuffix(c.file, ".yaml")
			src := spec.Template.Spec.Sources[releases]
			files := spec.Template.Spec.Sources[chart].Helm.ValueFiles
			assert.Equal(t, "$values/"+c.dir+"/"+c.file, argoTemplate(t, files[0], params), "env=%s %s: its own file first", env, app)
			assert.Equal(t, "$releases/"+c.file, argoTemplate(t, files[len(files)-1], params), "env=%s %s", env, app)
			patch := argoTemplate(t, spec.TemplatePatch, params)
			if c.delivered {
				assert.Equal(t, "http://forgejo-http.forgejo:3000/ops/releases", argoTemplate(t, src.RepoURL, params), "env=%s %s", env, app)
				assert.Equal(t, "main", argoTemplate(t, src.TargetRevision, params), "env=%s %s", env, app)
				assert.Contains(t, patch, "kargo.akuity.io/authorized-stage: "+app+":production", "env=%s %s", env, app)
				assert.Contains(t, patch, `kargo.akuity.io/project: "true"`, "env=%s %s", env, app)
				// Deleting or renaming its Kargo Project deletes the namespace it adopted, volumes and all, unless the
				// namespace keeps itself (the sandbox, 2026-11-24)
				assert.Contains(t, patch, `kargo.akuity.io/keep-namespace: "true"`, "env=%s %s", env, app)
				// Argo Rollouts moves the Services' selectors (both strategies) and, in a canary, the HTTPRoute's weights:
				// Argo CD must not put them back (ServerSideApply and RespectIgnoreDifferences are on for every Application)
				assert.Contains(t, patch, "/spec/selector/rollouts-pod-template-hash", "env=%s %s", env, app)
				// RespectIgnoreDifferences copies an ignored field from the live object by a JSON merge patch for a
				// custom resource such as HTTPRoute, which replaces a whole list: the route's rules stay as they run and a change in git never reaches them
				// (production, 2026-12-13: the blog's security headers). Only a canary needs its weights kept
				if app == "delivery-test" {
					assert.Contains(t, patch, ".spec.rules[].backendRefs[].weight", "env=%s %s: a canary", env, app)
				} else {
					assert.NotContains(t, patch, "kind: HTTPRoute", "env=%s %s: blue-green never moves the route", env, app)
				}
			} else {
				assert.Equal(t, "https://github.com/x/homelab", argoTemplate(t, src.RepoURL, params), "env=%s %s: no Forgejo for it", env, app)
				assert.Equal(t, "abc", argoTemplate(t, src.TargetRevision, params), "env=%s %s", env, app)
				assert.NotContains(t, patch, "kargo", "env=%s %s", env, app)
			}
		}
	}
}

// routesTraffic tells whether an app file renders a Rollout whose canary routes traffic (rawResources' manifests; read,
// not searched as text, so a comment naming trafficRouting does not count)
func routesTraffic(t *testing.T, raw []byte) bool {
	t.Helper()
	var app struct {
		RawResources map[string]struct {
			Manifest struct {
				Kind string `yaml:"kind"`
				Spec struct {
					Strategy struct {
						Canary struct {
							TrafficRouting map[string]any `yaml:"trafficRouting"`
						} `yaml:"canary"`
					} `yaml:"strategy"`
				} `yaml:"spec"`
			} `yaml:"manifest"`
		} `yaml:"rawResources"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &app))
	for _, r := range app.RawResources {
		if r.Manifest.Kind == "Rollout" && len(r.Manifest.Spec.Strategy.Canary.TrafficRouting) > 0 {
			return true
		}
	}
	return false
}

// The apps whose HTTPRoute weights Argo CD ignores are exactly those whose Rollout routes traffic (a canary through
// the Gateway API plugin): read from every app file, so a new canary app cannot lose its weights to a sync, and a
// blue-green app cannot lose its route changes
func TestCanaryAppsKeepTheirWeights(t *testing.T) {
	t.Parallel()
	appset := renderVelero(t, "system/argocd", "", `select(.kind == "ApplicationSet" and .metadata.name == "apps") | .spec.templatePatch`)
	files, err := filepath.Glob(filepath.Join(repo.Root(), "apps", "*.yaml"))
	require.NoError(t, err)
	fixtures, err := filepath.Glob(filepath.Join(repo.Root(), "test", "fixtures", "apps", "*.yaml"))
	require.NoError(t, err)
	for _, file := range append(files, fixtures...) {
		raw, err := os.ReadFile(file) //#nosec G304 -- a file of the repository
		require.NoError(t, err)
		name := strings.TrimSuffix(filepath.Base(file), ".yaml")
		params := map[string]any{
			"path":     map[string]any{"filename": filepath.Base(file), "path": filepath.Dir(file)},
			"metadata": map[string]any{"annotations": map[string]any{"repository": "https://github.com/x/homelab", "revision": "abc"}},
		}
		patch := argoTemplate(t, appset, params)
		canary := routesTraffic(t, raw)
		assert.Equal(t, canary, strings.Contains(patch, "backendRefs[].weight"), "%s: weights ignored exactly when it is a canary", name)
	}
}
