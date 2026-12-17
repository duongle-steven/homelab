package offline

import (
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

// One page per tool, as the docs spec's "Use the tools" names them
var toolPages = []string{"argocd.md", "grafana.md", "kiali.md", "forgejo.md", "zot.md",
	"argo-workflows.md", "kargo.md", "backstage.md", "openbao.md"}

// Every tool page's outline, in this order
var toolSections = []string{"## What it is for", "## Who may do what", "## Common tasks", "## When it breaks", "## More"}

func navSection(t *testing.T, name string) []string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repo.Root(), "mkdocs.yml"))
	require.NoError(t, err)
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(body, &doc))
	for _, section := range mappingValue(doc.Content[0], "nav").Content {
		if v := mappingValue(section, name); v != nil {
			return navLeaves(v)
		}
	}
	t.Fatalf("mkdocs.yml's nav has no %s section", name)
	return nil
}

// Each tool page exists, is in "Use the tools", and has the outline's sections in order
func TestToolPages(t *testing.T) {
	nav := navSection(t, "Use the tools")
	for _, page := range toolPages {
		body, err := os.ReadFile(filepath.Join(repo.Root(), "docs", "tools", page))
		if !assert.NoError(t, err, "tools/%s", page) {
			continue
		}
		assert.Contains(t, nav, "tools/"+page, "tools/%s is not under Use the tools", page)
		lines := strings.Split(string(body), "\n")
		at := 0
		for _, section := range toolSections {
			found := false
			for ; at < len(lines); at++ {
				if strings.TrimSpace(lines[at]) == section {
					found = true
					break
				}
			}
			assert.True(t, found, "tools/%s lacks %q, or has it out of order", page, section)
		}
	}
}

var e2eDescribe = regexp.MustCompile(`(?m)^var _ = Describe\("([A-Za-z0-9]+)"`)
var backticked = regexp.MustCompile("`([A-Za-z0-9]+)`")

// Every row of the shared page's rights table names the spec that proves it
func TestToolRightsNameSpecs(t *testing.T) {
	root := repo.Root()
	specs := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(root, "test", "e2e", "*.go"))
	require.NoError(t, err)
	for _, f := range files {
		body, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range e2eDescribe.FindAllStringSubmatch(string(body), -1) {
			specs[m[1]] = true
		}
	}
	body, err := os.ReadFile(filepath.Join(root, "docs", "tools", "index.md"))
	require.NoError(t, err)
	_, table, found := strings.Cut(string(body), "## What each group may do\n")
	require.True(t, found, "tools/index.md has no ## What each group may do")
	rows := 0
	for _, line := range strings.Split(table, "\n") {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "|---") || strings.HasPrefix(line, "| Tool") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "| "), "|")
		last := backticked.FindStringSubmatch(cells[len(cells)-1])
		if assert.NotNil(t, last, "row %q names no spec in its last cell", line) {
			assert.True(t, specs[last[1]], "row %q names %s, which is no spec in test/e2e", line, last[1])
		}
		rows++
	}
	assert.GreaterOrEqual(t, rows, 9, "one row per tool")
}
