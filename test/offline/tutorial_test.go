package offline

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/duongle-steven/homelab/test/internal/tutorial"
)

// Every tutorial chapter's parts, in this order (docs/superpowers/specs/2026-12-16-docs-design.md)
var tutorialSections = []string{"## What this layer does", "## Where it lives", "## See it run", "## Check yourself", "## Next"}

// Each chapter's label filter: its page's just dev --tests, its sandbox spec's labels and its test/scopes.yaml group
var tutorialChapters = map[string]string{
	"0-build-your-sandbox": "smoke",
	"1-the-toolbox":        "smoke",
	"2-gitops":             "argocd",
	"3-network-and-mesh":   "gateway || egress",
}

// Every offline snippet runs and shows what its page says it shows
func TestTutorialOfflineChecks(t *testing.T) {
	root := repo.Root()
	checks, err := tutorial.Load(root, "offline")
	require.NoError(t, err)
	for _, c := range checks {
		t.Run(c.Path, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			out, err := tutorial.Run(ctx, root, c)
			assert.NoError(t, err, out)
		})
	}
}

var questionBlock = regexp.MustCompile(`(?m)^\?\?\? question "[^"]+"\n((?:\n|    .*\n)+)`)

// Each chapter is in the nav, has the five parts in order, builds with its filter and links a decision record from
// every question
func TestTutorialChapters(t *testing.T) {
	root := repo.Root()
	nav := navSection(t, "Tutorial")
	for chapter, filter := range tutorialChapters {
		page := "tutorial/" + chapter + ".md"
		body, err := os.ReadFile(filepath.Join(root, "docs", page))
		if !assert.NoError(t, err, page) {
			continue
		}
		text := string(body)
		assert.Contains(t, nav, page, "%s is not under Tutorial", page)
		at := 0
		for _, section := range tutorialSections {
			i := strings.Index(text[at:], "\n"+section+"\n")
			if !assert.GreaterOrEqual(t, i, 0, "%s lacks %q, or has it out of order", page, section) {
				break
			}
			at += i + 1
		}
		assert.Contains(t, text, "just dev --tests '"+filter+"'", "%s: builds with another filter than its spec", page)
		questions := questionBlock.FindAllStringSubmatch(text, -1)
		assert.NotEmpty(t, questions, "%s has no ??? question", page)
		for _, q := range questions {
			assert.Contains(t, q[1], "reference/decisions/", "%s: a question links no decision record:\n%s", page, q[0])
		}
	}
}

// Every snippet is shown by exactly one page, and every chapter with snippets is known
func TestTutorialChecksIncluded(t *testing.T) {
	root := repo.Root()
	pages, err := filepath.Glob(filepath.Join(root, "docs", "tutorial", "*.md"))
	require.NoError(t, err)
	var texts []string
	for _, p := range pages {
		body, err := os.ReadFile(p)
		require.NoError(t, err)
		texts = append(texts, string(body))
	}
	for _, kind := range []string{"offline", "sandbox"} {
		checks, err := tutorial.Load(root, kind)
		require.NoError(t, err)
		for _, c := range checks {
			n := 0
			for _, text := range texts {
				n += strings.Count(text, `--8<-- "`+c.Path+`"`)
			}
			assert.Equal(t, 1, n, "%s: included %d times", c.Path, n)
		}
	}
	chapters, err := tutorial.Chapters(root)
	require.NoError(t, err)
	for _, chapter := range chapters {
		assert.Contains(t, tutorialChapters, chapter, "%s: no row in tutorialChapters", chapter)
	}
}

var writingKubectl = regexp.MustCompile(`kubectl\s+(?:\S+\s+)*?(apply|create|delete|edit|patch|annotate|label|scale|exec|cordon|drain|rollout\s+restart|replace|set)\b`)

// Sandbox snippets only read: they run beside the parallel main run
func TestTutorialSandboxChecksRead(t *testing.T) {
	root := repo.Root()
	checks, err := tutorial.Load(root, "sandbox")
	require.NoError(t, err)
	for _, c := range checks {
		body, err := os.ReadFile(filepath.Join(root, c.Path))
		require.NoError(t, err)
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			assert.False(t, writingKubectl.MatchString(line), "%s writes: %s", c.Path, line)
		}
	}
}

func TestTutorialSandboxChecksReadRefuses(t *testing.T) {
	for _, line := range []string{"kubectl -n x delete pod y", "kubectl annotate app x a=b", "kubectl -n a rollout restart deploy/b", "kubectl exec -it p -- sh"} {
		assert.True(t, writingKubectl.MatchString(line), line)
	}
	for _, line := range []string{"kubectl get nodes", "kubectl -n argocd get applications", "kubectl describe gateway x"} {
		assert.False(t, writingKubectl.MatchString(line), line)
	}
}

// docs/** stays skipped but the tutorial's sandbox snippets, which run their chapter's spec
func TestScopesSkipDocs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repo.Root(), "test", "scopes.yaml"))
	require.NoError(t, err)
	var scopes struct {
		Skip   []string `yaml:"skip"`
		Groups []struct {
			Paths []string `yaml:"paths"`
			Tests string   `yaml:"tests"`
		} `yaml:"groups"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &scopes))
	match := func(globs []string, file string) bool {
		for _, g := range globs {
			if ok, _ := doublestar.Match(g, file); ok {
				return true
			}
		}
		return false
	}
	for _, file := range []string{"docs/how-to/install/sandbox.md", "docs/tutorial/2-gitops.md", "docs/superpowers/specs/x.md",
		"docs/index.md", "docs/tools/zot.md", "docs/reference/generated/scripts.md", "docs/tutorial/checks/2-gitops/offline-1.sh"} {
		assert.True(t, match(scopes.Skip, file), "%s is not skipped", file)
	}
	for chapter, filter := range tutorialChapters {
		file := "docs/tutorial/checks/" + chapter + "/sandbox-1.sh"
		assert.False(t, match(scopes.Skip, file), "%s is skipped", file)
		var tests []string
		for _, g := range scopes.Groups {
			if match(g.Paths, file) {
				tests = append(tests, g.Tests)
			}
		}
		assert.Equal(t, []string{"(" + filter + ") && tutorial"}, tests, "%s", file)
	}
}

