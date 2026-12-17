package offline

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/duongle-steven/homelab/test/internal/repo"
)

// docsReviewPages are the pages people read and the review keeps true to the code: every page under docs/ except the
// specs and plans (history), the generated pages (lab docs check keeps those) and the decision records (their own
// format test)
func docsReviewPages(t *testing.T) []string {
	t.Helper()
	root := repo.Root()
	var pages []string
	err := filepath.WalkDir(filepath.Join(root, "docs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch rel {
			case "docs/superpowers", "docs/reference/generated", "docs/reference/decisions":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".md") {
			pages = append(pages, rel)
		}
		return nil
	})
	require.NoError(t, err)
	require.NotEmpty(t, pages)
	return pages
}

var (
	fencedBlock = regexp.MustCompile("(?s)```[^\n]*\n(.*?)```")
	inlineCode  = regexp.MustCompile("`([^`\n]+)`")
	repoPath    = regexp.MustCompile(`^(apps|backstage|cli|docs|infra|platform|scripts|system|test|\.github)/[A-Za-z0-9_./-]*$|^(justfile|mkdocs\.yml|renovate\.json5|flake\.nix|CLAUDE\.md)$`)
	justCall    = regexp.MustCompile(`(?m)(?:^|[\s(;&|$])just\s+([A-Za-z][A-Za-z0-9_-]*)`)
	labCall     = regexp.MustCompile(`(?m)(?:^|[\s(;&|$])lab((?:\s+[a-z][a-z0-9-]*)+)`)
)

// docsCode is every piece of code a page shows: its fenced blocks and its inline code spans
func docsCode(t *testing.T, page string) []string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repo.Root(), page))
	require.NoError(t, err)
	text := string(body)
	var code []string
	for _, m := range fencedBlock.FindAllStringSubmatch(text, -1) {
		code = append(code, m[1])
	}
	for _, m := range inlineCode.FindAllStringSubmatch(fencedBlock.ReplaceAllString(text, ""), -1) {
		code = append(code, m[1])
	}
	return code
}

// notInGit are the paths a page names that a run writes or the reader creates: kubeconfigs (OpenTofu writes them),
// the e2e reports (the suite), and a staging's files (whoever has one writes them, docs/how-to/install/staging.md)
func notInGit(path string) bool {
	return strings.HasSuffix(path, "/kubeconfig.yaml") || strings.HasPrefix(path, "test/reports/") ||
		path == "infra/staging" || strings.HasPrefix(path, "infra/staging/")
}

// Every repository path a page names in its code exists: placeholders (<name>, *, {) and absolute paths are skipped
func TestDocsRepoPathsExist(t *testing.T) {
	root := repo.Root()
	for _, page := range docsReviewPages(t) {
		for _, code := range docsCode(t, page) {
			for _, word := range strings.Fields(code) {
				word = strings.Trim(word, `"'(),;:`)
				word = strings.TrimPrefix(word, "./")
				if i := strings.IndexAny(word, ":#"); i > 0 {
					word = word[:i]
				}
				if strings.ContainsAny(word, "<>*{}$") || !repoPath.MatchString(word) {
					continue
				}
				if notInGit(word) {
					continue
				}
				_, err := os.Stat(filepath.Join(root, strings.TrimSuffix(word, "/")))
				assert.NoError(t, err, "%s names %s", page, word)
			}
		}
	}
}

// The first word after `just` in a page's code is one of the justfile's recipes or modules
func TestDocsJustRecipesExist(t *testing.T) {
	cmd := exec.Command("just", "--summary")
	cmd.Dir = repo.Root()
	out, err := cmd.Output()
	require.NoError(t, err)
	known := map[string]bool{}
	for _, name := range strings.Fields(string(out)) {
		known[strings.SplitN(name, "::", 2)[0]] = true
	}
	for _, page := range docsReviewPages(t) {
		for _, code := range docsCode(t, page) {
			for _, m := range justCall.FindAllStringSubmatch(code, -1) {
				assert.True(t, known[m[1]], "%s runs just %s, which the justfile does not have", page, m[1])
			}
		}
	}
}

// `lab a b ...` names a command with a generated page (docs/reference/generated/cli/lab_a_b.md): the words are walked
// down while a page exists, and a word after a command that has subcommands must be one of them
func TestDocsLabCommandsExist(t *testing.T) {
	dir := filepath.Join(repo.Root(), "docs", "reference", "generated", "cli")
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name+".md"))
		return err == nil
	}
	hasChildren := func(name string) bool {
		children, _ := filepath.Glob(filepath.Join(dir, name+"_*.md"))
		return len(children) > 0
	}
	for _, page := range docsReviewPages(t) {
		for _, code := range docsCode(t, page) {
			for _, m := range labCall.FindAllStringSubmatch(code, -1) {
				words := strings.Fields(m[1])
				name := "lab"
				for _, word := range words {
					next := name + "_" + word
					if exists(next) {
						name = next
						continue
					}
					assert.False(t, hasChildren(name), "%s runs %s %s: no such subcommand", page, strings.ReplaceAll(name, "_", " "), word)
					break
				}
				assert.NotEqual(t, "lab", name, "%s runs lab%s: no such command", page, m[1])
			}
		}
	}
}

// The Explanation pages, in the spec's order (docs/superpowers/specs/2026-12-16-docs-design.md, 5): each links at
// least one decision record of its area, as the records' index groups them
var explanationAreas = []struct{ page, recordArea string }{
	{"gitops.md", "GitOps"},
	{"network-and-mesh.md", "Network"},
	{"secrets.md", "Secrets"},
	{"identity.md", "Identity"},
	{"policy-and-security.md", "Security"},
	{"observability.md", "Observability"},
	{"storage-and-backups.md", "Storage"},
	{"ci-and-delivery.md", "CI and delivery"},
	{"nodes-and-power.md", "Nodes"},
	{"testing.md", "Testing"},
}

// recordsByArea reads the decision records' index: its "## <area>" sections and the record files each links
func recordsByArea(t *testing.T) map[string][]string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repo.Root(), "docs", "reference", "decisions", "index.md"))
	require.NoError(t, err)
	areas := map[string][]string{}
	area := ""
	link := regexp.MustCompile(`\]\(([a-z0-9-]+\.md)\)`)
	for _, line := range strings.Split(string(body), "\n") {
		if strings.HasPrefix(line, "## ") {
			area = strings.TrimPrefix(line, "## ")
			continue
		}
		for _, m := range link.FindAllStringSubmatch(line, -1) {
			areas[area] = append(areas[area], m[1])
		}
	}
	return areas
}

// Each Explanation page exists, is in mkdocs.yml's nav, and links a decision record of its area
func TestExplanationAreas(t *testing.T) {
	root := repo.Root()
	records := recordsByArea(t)
	nav, err := os.ReadFile(filepath.Join(root, "mkdocs.yml"))
	require.NoError(t, err)
	for _, a := range explanationAreas {
		body, err := os.ReadFile(filepath.Join(root, "docs", "explanation", a.page))
		if !assert.NoError(t, err, "explanation/%s", a.page) {
			continue
		}
		assert.Contains(t, string(nav), "explanation/"+a.page, "explanation/%s is not in the nav", a.page)
		require.NotEmpty(t, records[a.recordArea], "no records under ## %s on the index", a.recordArea)
		linked := false
		for _, record := range records[a.recordArea] {
			linked = linked || strings.Contains(string(body), "../reference/decisions/"+record)
		}
		assert.True(t, linked, "explanation/%s links no record of %s", a.page, a.recordArea)
	}
	// Every area of the records' index has its page, and every record is linked from at least one Explanation page
	assert.Len(t, explanationAreas, len(records), "an Explanation page per area of the decision records' index")
	var all strings.Builder
	for _, a := range explanationAreas {
		body, _ := os.ReadFile(filepath.Join(root, "docs", "explanation", a.page))
		all.Write(body)
	}
	for area, list := range records {
		for _, record := range list {
			assert.Contains(t, all.String(), "../reference/decisions/"+record, "record %s (%s) is linked from no Explanation page", record, area)
		}
	}
}
