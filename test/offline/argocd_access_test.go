package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 12b-3a step 1 (docs/superpowers/specs/2026-11-29-kyverno-enforce-design.md): "from git" means from the homelab's
// own repositories, Applications come only from the ApplicationSets, and an incident can pause one Application

// sourceAllowed reports whether a repository URL matches one of AppProject sourceRepos' patterns (a trailing * matches
// any rest of the URL, as the patterns here use it)
func sourceAllowed(url string, patterns []string) bool {
	for _, p := range patterns {
		if p == url || (strings.HasSuffix(p, "*") && strings.HasPrefix(url, strings.TrimSuffix(p, "*"))) {
			return true
		}
	}
	return false
}

func TestArgoCDSourceRepos(t *testing.T) {
	assert.True(t, sourceAllowed("http://forgejo-http.forgejo:3000/ops/homelab", []string{"http://forgejo-http.forgejo:3000/ops/*"}))
	assert.False(t, sourceAllowed("https://github.com/someone/else", []string{"https://github.com/duongle-steven/homelab"}))

	repository := map[string][]string{
		// production reads the seed until Argo CD's token reads Forgejo, then ops/homelab
		"":    {"https://github.com/duongle-steven/homelab", "http://forgejo-http.forgejo:3000/ops/homelab"},
		"dev": {"https://github.com/duongle-steven/homelab"},
	}
	annotation := regexp.MustCompile(`\{\{ *\.metadata\.annotations\.repository *\}\}`)
	literal := regexp.MustCompile(`https?://[^ {}|"']+`)
	for env, repos := range repository {
		patterns := strings.Split(render.Yq(t, "system/argocd-config", env, `select(.kind == "AppProject" and .metadata.name == "default") | .spec.sourceRepos[]`), "\n")
		require.NotEmpty(t, patterns[0], "env=%q: AppProject default renders", env)
		assert.NotContains(t, patterns, "*", "env=%q: no wildcard for every repository", env)
		sources := strings.Split(render.Yq(t, "system/argocd", env, `select(.kind == "ApplicationSet") | .spec.template.spec.sources[].repoURL`), "\n")
		require.NotEmpty(t, sources)
		for _, source := range sources {
			urls := literal.FindAllString(annotation.ReplaceAllString(source, ""), -1)
			if annotation.MatchString(source) {
				urls = append(urls, repos...)
			}
			require.NotEmpty(t, urls, "env=%q: %s names no repository", env, source)
			for _, url := range urls {
				assert.True(t, sourceAllowed(url, patterns), "env=%q: %s is not in AppProject default's sourceRepos %v", env, url, patterns)
			}
		}
	}
}

// homelab-admins keep everything an incident needs on Applications but create none: Applications come from the
// ApplicationSets in git, so an exception cannot arrive through an app pointed at another repository
func TestArgoCDAdminCannotCreate(t *testing.T) {
	csv := render.Yq(t, "system/argocd", "", `select(.kind == "ConfigMap" and .metadata.name == "argocd-rbac-cm") | .data["policy.csv"]`)
	require.NotEmpty(t, csv)
	assert.Contains(t, csv, "g, homelab-admins, role:homelab-admin")
	assert.NotContains(t, csv, "g, homelab-admins, role:admin")
	for _, action := range []string{"get", "update", "sync", "delete", "action/*"} {
		assert.Contains(t, csv, "p, role:homelab-admin, applications, "+action+", */*, allow", action)
	}
	// Argo CD 3 no longer lets update and delete reach an Application's resources: the live fix of an incident needs
	// update/* and delete/*
	assert.Contains(t, csv, "p, role:homelab-admin, applications, update/*, */*, allow")
	assert.Contains(t, csv, "p, role:homelab-admin, applications, delete/*, */*, allow")
	assert.Contains(t, csv, "p, role:homelab-admin, exec, create, */*, allow")
	assert.Contains(t, csv, "p, role:homelab-admin, logs, get, */*, allow")
	for _, line := range strings.Split(csv, "\n") {
		if strings.HasPrefix(line, "p, role:homelab-admin, applications, ") {
			// override syncs local manifests or another revision through the application controller, which
			// PolicyException admission trusts: nothing unreviewed reaches the cluster that way
			assert.NotRegexp(t, `applications, (create|override|\*),`, line)
		}
		if strings.HasPrefix(line, "p, role:homelab-admin, projects, ") {
			assert.Contains(t, line, "projects, get,", "an admin cannot widen a project's repositories in the UI")
		}
	}
	// The incident pause: an Application whose auto-sync an admin turns off is not put back by its ApplicationSet
	for _, env := range []string{"", "dev"} {
		pointers := render.Yq(t, "system/argocd", env, `select(.kind == "ApplicationSet") | .spec.ignoreApplicationDifferences[].jsonPointers[]`)
		assert.Equal(t, "/spec/syncPolicy/automated\n/spec/syncPolicy/automated", pointers, "env=%q: both ApplicationSets", env)
	}
}

// An Application left with auto-sync off reminds a person after a day (the incident pause, then the fix in git)
func TestArgoCDAutoSyncPausedRule(t *testing.T) {
	rule := `select(.kind == "PrometheusRule" and .metadata.name == "argocd")`
	alert := render.Yq(t, "system/argocd-config", "", rule+` | .spec.groups[].rules[] | select(.alert == "ArgoCDAutoSyncPaused")`)
	require.NotEmpty(t, alert)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "rules.yaml"), []byte(render.Yq(t, "system/argocd-config", "", rule+` | .spec`)), 0o600))
	tests, err := os.ReadFile(filepath.Join(repo.Root(), "test/offline/fixtures/argocd-rule-tests.yaml"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tests.yaml"), tests, 0o600))
	out, err := exec.Command("promtool", "test", "rules", filepath.Join(dir, "tests.yaml")).CombinedOutput()
	require.NoError(t, err, "promtool test rules:\n%s", out)
}
