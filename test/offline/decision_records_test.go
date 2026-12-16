package offline

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/duongle-steven/homelab/test/internal/repo"
)

const decisionsDir = "docs/reference/decisions"

// The sections every decision record has, in this order (docs/superpowers/specs/2026-12-16-docs-design.md, "6. Reference")
var decisionSections = []string{"Context", "Decision", "Alternatives considered", "Consequences", "What would change it", "Sources"}

var (
	specSource     = regexp.MustCompile(`^- \[[^\]]+\]\(https://github\.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/([^)]+)\)$`)
	roadmapSource  = regexp.MustCompile("^- `CLAUDE\\.md`, roadmap step \\S+$")
	upstreamSource = "- Upstream's decision records (khuedoan/homelab)"
)

// decisionRecords returns each record's slug and text, the index left out
func decisionRecords(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(repo.Root(), decisionsDir, "*.md"))
	require.NoError(t, err)
	records := map[string]string{}
	for _, p := range paths {
		if filepath.Base(p) == "index.md" {
			continue
		}
		data, err := os.ReadFile(p)
		require.NoError(t, err)
		records[strings.TrimSuffix(filepath.Base(p), ".md")] = string(data)
	}
	require.NotEmpty(t, records, "at least one record in %s", decisionsDir)
	return records
}

func TestDecisionRecordsFormat(t *testing.T) {
	root := repo.Root()
	for slug, text := range decisionRecords(t) {
		lines := strings.Split(text, "\n")
		assert.True(t, strings.HasPrefix(lines[0], "# "), "%s: starts with its title", slug)
		paragraphs := strings.Split(text, "\n\n")
		assert.True(t, len(paragraphs) > 1 && strings.Contains(paragraphs[1], "Replaces: "),
			"%s: its second paragraph says what it replaced (Replaces: ...)", slug)

		var sections []string
		var sources []string
		inSources := false
		for _, l := range lines {
			if strings.HasPrefix(l, "## ") {
				sections = append(sections, strings.TrimPrefix(l, "## "))
				inSources = l == "## Sources"
				continue
			}
			if inSources && strings.HasPrefix(l, "- ") {
				sources = append(sources, l)
			}
		}
		assert.Equal(t, decisionSections, sections, "%s: its sections", slug)
		assert.NotEmpty(t, sources, "%s: names at least one source", slug)
		for _, s := range sources {
			if m := specSource.FindStringSubmatch(s); m != nil {
				assert.FileExists(t, filepath.Join(root, "docs/superpowers/specs", m[1]), "%s: source names a missing spec", slug)
				continue
			}
			assert.True(t, roadmapSource.MatchString(s) || s == upstreamSource,
				"%s: a source is a spec's GitHub link, a roadmap step or upstream's records: %q", slug, s)
		}
	}
}

func TestDecisionRecordsListed(t *testing.T) {
	root := repo.Root()
	index, err := os.ReadFile(filepath.Join(root, decisionsDir, "index.md"))
	require.NoError(t, err)
	mkdocs, err := os.ReadFile(filepath.Join(root, "mkdocs.yml"))
	require.NoError(t, err)
	records := decisionRecords(t)
	for slug := range records {
		assert.Contains(t, string(index), "("+slug+".md)", "the index lists %s", slug)
		assert.Contains(t, string(mkdocs), decisionsDir[len("docs/"):]+"/"+slug+".md", "the nav lists %s", slug)
	}
	for _, m := range regexp.MustCompile(`\]\(([a-z0-9-]+)\.md\)`).FindAllStringSubmatch(string(index), -1) {
		_, ok := records[m[1]]
		assert.True(t, ok, "the index links %s.md, which is no record", m[1])
	}
}
