package offline

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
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
	"3-network-and-mesh":   "egress || (gateway && !forgejo && !zot && !public)",
	// The label secrets pulls groups metrics, observability, git and ci: its specs check consumers there
	"4-secrets":             "smoke",
	"5-identity":            "identity",
	"6-policy-and-security": "policy",
	// Beyond the core (the spec: only chapters 1 to 6 share it): each page names the groups its filter deploys
	"7-observability":       "monitoring || logs",
	"8-storage-and-backups": "storage",
	"9-ci-and-delivery":     "ci",
	"10-the-apps":           "glance || actual-budget",
	// A read-through (the spec): the testbed and production need what a sandbox has not, so no sandbox run
	"11-from-sandbox-to-real-nodes": "",
}

// coreChapter: chapters 0 to 6 build the core only
func coreChapter(chapter string) bool {
	n, err := strconv.Atoi(strings.SplitN(chapter, "-", 2)[0])
	return err == nil && n <= 6
}

// tutorialGroups: the deploy groups beyond the core that a chapter's filter builds
func tutorialGroups(t *testing.T, filter string) []string {
	cmd := exec.Command("go", "run", "./cmd/lab", "test", "scope", "--groups", "--tests", filter)
	cmd.Dir = filepath.Join(repo.Root(), "cli")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.Fields(string(out))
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
		if filter == "" {
			assert.NotContains(t, text, "just dev --tests", "%s is a read-through: it builds no sandbox", page)
			sandbox, err := filepath.Glob(filepath.Join(root, tutorial.Dir, chapter, "sandbox-*.sh"))
			require.NoError(t, err)
			assert.Empty(t, sandbox, "%s is a read-through: its checks run offline", page)
		} else {
			assert.Contains(t, text, "just dev --tests '"+filter+"'", "%s: builds with another filter than its spec", page)
		}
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

// What a sandbox snippet may run: kubectl's reading verbs, and text filters on their output
var (
	readingKubectl = map[string]bool{"get": true, "describe": true, "logs": true, "top": true, "explain": true,
		"api-resources": true, "api-versions": true, "version": true, "config current-context": true, "config view": true,
		"auth can-i": true, "cluster-info": true}
	textFilters   = map[string]bool{"grep": true, "jq": true, "yq": true, "head": true, "tail": true, "sort": true, "uniq": true, "wc": true, "cut": true, "tr": true, "awk": true, "echo": true}
	kubectlValued = map[string]bool{"-n": true, "--namespace": true, "--context": true, "--kubeconfig": true, "-l": true, "--selector": true, "-o": true, "--output": true}
)

// sandboxSnippetReads fails on any command in script (continuation lines joined, each stage of a pipe or a && / ;
// list) that is neither kubectl reading nor a text filter: an allow-list, since a list of writers always has holes
func sandboxSnippetReads(script string) error {
	script = strings.ReplaceAll(script, "\\\n", " ")
	for _, line := range strings.Split(script, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, stage := range splitStages(line) {
			words := strings.Fields(stage)
			if len(words) == 0 {
				continue
			}
			if textFilters[words[0]] {
				continue
			}
			if words[0] != "kubectl" {
				return fmt.Errorf("runs %q: only kubectl's reading verbs and text filters", words[0])
			}
			var verb []string
			for i := 1; i < len(words) && len(verb) < 2; i++ {
				w := words[i]
				if strings.HasPrefix(w, "-") {
					if kubectlValued[w] {
						i++
					}
					continue
				}
				verb = append(verb, w)
			}
			if len(verb) == 0 || !(readingKubectl[verb[0]] || len(verb) == 2 && readingKubectl[verb[0]+" "+verb[1]]) {
				return fmt.Errorf("kubectl %s: not a reading verb", strings.Join(verb, " "))
			}
		}
	}
	return nil
}

// splitStages splits a command line on |, && and ; outside quotes
func splitStages(line string) []string {
	var stages []string
	var cur strings.Builder
	var quote rune
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == '|' || r == ';' || r == '&':
			stages = append(stages, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	return append(stages, cur.String())
}

// Sandbox snippets only read: they run beside the parallel main run
func TestTutorialSandboxChecksRead(t *testing.T) {
	root := repo.Root()
	checks, err := tutorial.Load(root, "sandbox")
	require.NoError(t, err)
	for _, c := range checks {
		body, err := os.ReadFile(filepath.Join(root, c.Path))
		require.NoError(t, err)
		assert.NoError(t, sandboxSnippetReads(string(body)), c.Path)
	}
}

func TestTutorialSandboxChecksReadRefuses(t *testing.T) {
	for _, script := range []string{"kubectl -n x delete pod y", "kubectl annotate app x a=b", "kubectl -n a rollout restart deploy/b",
		"kubectl exec -it p -- sh", "kubectl run x --image=y", "kubectl debug node/x", "kubectl cp a b", "kubectl rollout undo deploy/x",
		"kubectl port-forward svc/x 80", "helm upgrade x y", "curl -X POST https://x", "bao write x", "just dev", "scripts/get-status",
		"kubectl -n x \\\n  delete pod y", "kubectl get pods | xargs kubectl delete"} {
		assert.Error(t, sandboxSnippetReads(script), script)
	}
	for _, script := range []string{"kubectl get nodes", "kubectl -n argocd get applications", "kubectl describe gateway x",
		"kubectl get ns -l a=b", "kubectl get cm set-x", "kubectl config current-context",
		"kubectl -n x get networkpolicy -o jsonpath='{.items}' | grep a | sort | head -3", "# a comment\nkubectl logs deploy/x"} {
		assert.NoError(t, sandboxSnippetReads(script), script)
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
		if filter == "" {
			continue
		}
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

// Each chapter's filter builds the core only (chapters 0-6; later chapters name their groups): a reader on the
// smallest machine Requirements allows runs it, and a label added to a spec cannot quietly grow it
func TestTutorialChaptersCoreOnly(t *testing.T) {
	for chapter, filter := range tutorialChapters {
		if coreChapter(chapter) {
			assert.Empty(t, tutorialGroups(t, filter), "%s: %q deploys groups beyond the core", chapter, filter)
		}
	}
}

// A chapter beyond the core names, on its page, every group its filter deploys: the reader sees the cost first
func TestTutorialChaptersNameTheirGroups(t *testing.T) {
	for chapter, filter := range tutorialChapters {
		if coreChapter(chapter) || filter == "" {
			continue
		}
		page, err := os.ReadFile(filepath.Join(repo.Root(), "docs", "tutorial", chapter+".md"))
		if !assert.NoError(t, err, chapter) {
			continue
		}
		groups := tutorialGroups(t, filter)
		assert.NotEmpty(t, groups, "%s: %q builds the core only: list it with chapters 0 to 6", chapter, filter)
		for _, g := range groups {
			assert.Contains(t, string(page), "`"+g+"`", "%s: the page does not name group %s", chapter, g)
		}
	}
}

// Every numbered page in docs/tutorial/ is a chapter with a row in tutorialChapters
func TestTutorialChaptersListed(t *testing.T) {
	pages, err := filepath.Glob(filepath.Join(repo.Root(), "docs", "tutorial", "[0-9]*.md"))
	require.NoError(t, err)
	for _, p := range pages {
		chapter := strings.TrimSuffix(filepath.Base(p), ".md")
		assert.Contains(t, tutorialChapters, chapter, "%s has no row in tutorialChapters", chapter)
	}
}
