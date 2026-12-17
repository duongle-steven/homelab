package offline

import (
	"fmt"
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
		for _, p := range decisionRecordProblems(root, slug, text) {
			t.Error(p)
		}
	}
}

// decisionRecordProblems lists what is wrong with one record: its title, its Replaces line, its sections and their
// order, and its sources (each a spec that exists, a roadmap step or upstream's records; nothing else under Sources)
func decisionRecordProblems(root, slug, text string) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(slug+": "+format, args...)) }
	lines := strings.Split(text, "\n")
	if !strings.HasPrefix(lines[0], "# ") {
		add("starts with its title")
	}
	paragraphs := strings.Split(text, "\n\n")
	if len(paragraphs) < 2 || !strings.Contains(paragraphs[1], "Replaces: ") {
		add("its second paragraph says what it replaced (Replaces: ...)")
	}
	var sections, sources []string
	inSources := false
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "## "):
			sections = append(sections, strings.TrimPrefix(l, "## "))
			inSources = l == "## Sources"
		case inSources && strings.HasPrefix(l, "- "):
			sources = append(sources, l)
		case inSources && strings.TrimSpace(l) != "":
			add("a line under Sources that is no source: %q", l)
		}
	}
	if strings.Join(sections, "|") != strings.Join(decisionSections, "|") {
		add("its sections are %v, want %v", sections, decisionSections)
	}
	if len(sources) == 0 {
		add("names no source")
	}
	for _, s := range sources {
		if m := specSource.FindStringSubmatch(s); m != nil {
			if _, err := os.Stat(filepath.Join(root, "docs/superpowers/specs", m[1])); err != nil {
				add("source names a missing spec %s", m[1])
			}
			continue
		}
		if !roadmapSource.MatchString(s) && s != upstreamSource {
			add("a source is a spec's GitHub link, a roadmap step or upstream's records: %q", s)
		}
	}
	return problems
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

// A plain-text line under Sources would name a spec the test never checks
func TestDecisionRecordProblemsSourcesProse(t *testing.T) {
	record := "# T\n\nWhat. Replaces: nothing.\n\n## Context\n\n## Decision\n\n## Alternatives considered\n\n## Consequences\n\n" +
		"## What would change it\n\n## Sources\n\n- `CLAUDE.md`, roadmap step 1\nsee the old-name-design.md spec\n"
	problems := decisionRecordProblems(repo.Root(), "t", record)
	assert.NotEmpty(t, problems, "prose under Sources is refused")
	assert.Empty(t, decisionRecordProblems(repo.Root(), "t", strings.Replace(record, "see the old-name-design.md spec\n", "", 1)))
}
