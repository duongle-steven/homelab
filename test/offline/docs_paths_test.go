package offline

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/duongle-steven/homelab/test/internal/repo"
)

var docsPath = regexp.MustCompile(`docs/[A-Za-z0-9_./-]+\.md`)

// docsPathSources are the files outside docs/ that name docs pages to people: CLI messages, scripts, recipes, the
// catalog, workflows, CLAUDE.md and the pages themselves. The specs and plans in docs/superpowers are history and keep their old links.
func docsPathSources(t *testing.T) []string {
	t.Helper()
	root := repo.Root()
	files := []string{"CLAUDE.md", "README.md", "justfile", "test/scopes.yaml"}
	for _, dir := range []string{"cli", "scripts", ".github", "infra/_modules", "docs"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".terragrunt-cache" || d.Name() == "__pycache__" || d.Name() == "superpowers" {
					return filepath.SkipDir
				}
				return nil
			}
			// Go tests name made-up pages as fixtures
			if strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, rel)
			return nil
		})
		require.NoError(t, err)
	}
	return files
}

// Every docs page a person is pointed to exists: a moved page breaks a CLI message or a script's hint silently
// (18a-1, docs/superpowers/specs/2026-12-16-docs-design.md)
func TestDocsPathsExist(t *testing.T) {
	root := repo.Root()
	for _, file := range docsPathSources(t) {
		body, err := os.ReadFile(filepath.Join(root, file))
		require.NoError(t, err)
		for _, match := range docsPath.FindAllString(string(body), -1) {
			if strings.HasPrefix(match, "docs/superpowers/") {
				continue
			}
			assert.FileExists(t, filepath.Join(root, match), "%s names %s", file, match)
		}
	}
}

// mkdocsRedirects reads mkdocs.yml's redirects plugin map. mkdocs.yml carries !!python/name tags, so it is walked as
// nodes rather than decoded into a struct.
func mkdocsRedirects(t *testing.T) map[string]string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repo.Root(), "mkdocs.yml"))
	require.NoError(t, err)
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(body, &doc))
	plugins := mappingValue(doc.Content[0], "plugins")
	require.NotNil(t, plugins, "mkdocs.yml has no plugins")
	for _, plugin := range plugins.Content {
		redirects := mappingValue(plugin, "redirects")
		if redirects == nil {
			continue
		}
		maps := mappingValue(redirects, "redirect_maps")
		require.NotNil(t, maps, "the redirects plugin has no redirect_maps")
		out := map[string]string{}
		for i := 0; i+1 < len(maps.Content); i += 2 {
			out[maps.Content[i].Value] = maps.Content[i+1].Value
		}
		return out
	}
	t.Fatal("mkdocs.yml has no redirects plugin")
	return nil
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// The pages 18a-1 moved keep their old URLs: one redirect per page that was under these directories, the decision
// records' old page, and each page docs PR 4 folded into another
func TestDocsRedirects(t *testing.T) {
	root := repo.Root()
	moved := []string{"installation/", "getting-started/", "how-to-guides/", "concepts/", "reference/architecture/decision-records.md",
		// docs PR 4 (Explanation and How-to): pages folded into the Explanation or into another how-to page
		"explanation/certificate-management.md", "how-to/operate/alternate-dns-setup.md",
		"how-to/operate/expose-services-to-the-internet.md", "explanation/secrets-management.md", "explanation/pxe-boot.md", "explanation/development-shell.md",
		"how-to/install/production/first-deploy.md",
		// docs PR 5 (Use the tools)
		"how-to/operate/kiali.md"}
	redirects := mkdocsRedirects(t)
	assert.Len(t, redirects, 56, "one redirect per page moved out of %v", moved)
	for from, to := range redirects {
		known := false
		for _, prefix := range moved {
			known = known || strings.HasPrefix(from, prefix)
		}
		assert.True(t, known, "redirect from %s, outside the moved directories", from)
		assert.NoFileExists(t, filepath.Join(root, "docs", from), "redirect from a page that still exists")
		assert.FileExists(t, filepath.Join(root, "docs", to), "redirect from %s to a missing page", from)
	}
}

// navLeaves collects every page path under a nav node
func navLeaves(node *yaml.Node) []string {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.ScalarNode {
		return []string{node.Value}
	}
	var out []string
	if node.Kind == yaml.MappingNode {
		for i := 1; i < len(node.Content); i += 2 {
			out = append(out, navLeaves(node.Content[i])...)
		}
		return out
	}
	for _, c := range node.Content {
		out = append(out, navLeaves(c)...)
	}
	return out
}

// The records and measurements docs PR 4 moved out of the how-to pages are Reference pages, listed under Reference
func TestReferencePagesInNav(t *testing.T) {
	root := repo.Root()
	body, err := os.ReadFile(filepath.Join(root, "mkdocs.yml"))
	require.NoError(t, err)
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(body, &doc))
	var reference []string
	for _, section := range mappingValue(doc.Content[0], "nav").Content {
		if v := mappingValue(section, "Reference"); v != nil {
			reference = navLeaves(v)
		}
	}
	require.NotEmpty(t, reference, "mkdocs.yml's nav has no Reference section")
	for _, page := range []string{"reference/first-deploy.md", "reference/measurements.md"} {
		assert.FileExists(t, filepath.Join(root, "docs", page))
		assert.Contains(t, reference, page, "%s is not in the Reference nav", page)
	}
}

// The How-to nav has the spec's four groups, in order, and Extend lists its four pages
func TestHowToNav(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(repo.Root(), "mkdocs.yml"))
	require.NoError(t, err)
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(body, &doc))
	var howTo *yaml.Node
	for _, section := range mappingValue(doc.Content[0], "nav").Content {
		if v := mappingValue(section, "How-to guides"); v != nil {
			howTo = v
		}
	}
	require.NotNil(t, howTo, "mkdocs.yml's nav has no How-to guides section")
	var groups []string
	pages := map[string][]string{}
	for _, item := range howTo.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		name := item.Content[0].Value
		groups = append(groups, name)
		pages[name] = navLeaves(item.Content[1])
	}
	assert.Equal(t, []string{"Install", "Operate", "Extend", "Troubleshoot"}, groups)
	assert.Equal(t, []string{"how-to/extend/add-an-app.md", "how-to/extend/add-a-component.md",
		"how-to/extend/onboard-a-user.md", "how-to/extend/write-the-docs.md", "how-to/extend/add-a-lab-command.md"}, pages["Extend"])
}
