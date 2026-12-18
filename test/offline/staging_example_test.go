package offline

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The staging guide's example files (docs/how-to/install/staging.md, docs/superpowers/specs/2026-12-17-portability-design.md):
// never run, but checked against the schema and production's units, and every one shown on the page
func TestStagingExample(t *testing.T) {
	root := repo.Root()
	example := filepath.Join(root, "docs", "how-to", "install", "staging-example")
	config := filepath.Join(example, "cluster", "config.json")

	cmd := exec.Command(filepath.Join(root, "scripts", "check-env-config"), "--schema-only", config)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	var staging, production map[string]any
	raw, err := os.ReadFile(config)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &staging))
	raw, err = os.ReadFile(filepath.Join(root, "infra", "production", "cluster", "config.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &production))
	assert.NotContains(t, staging, "release_proof", "a staging proves releases; nothing proves it")
	assert.NotEqual(t, production["domain"], staging["domain"])
	assert.NotEqual(t, production["zone"], staging["zone"], "a zone of its own, as the page recommends")
	assert.True(t, staging["domain"] == staging["zone"] || strings.HasSuffix(staging["domain"].(string), "."+staging["zone"].(string)))

	units := func(dir string) []string {
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		var names []string
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		return names
	}
	assert.Equal(t, units(filepath.Join(root, "infra", "production")), units(example),
		"the example's units follow production's: add a unit's example beside it")

	page, err := os.ReadFile(filepath.Join(root, "docs", "how-to", "install", "staging.md"))
	require.NoError(t, err)
	require.NoError(t, filepath.WalkDir(example, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		assert.Contains(t, string(page), `--8<-- "`+rel+`"`, "the page does not show %s", rel)
		return nil
	}))
}

// Step 16 kept the outward features required (docs/superpowers/specs/2026-12-17-portability-design.md): no page
// promises it makes them optional
func TestNoPromiseOfStep16(t *testing.T) {
	root := repo.Root()
	require.NoError(t, filepath.WalkDir(filepath.Join(root, "docs"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "superpowers" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		body, err := os.ReadFile(path)
		require.NoError(t, err)
		for _, promise := range []string{"step 16 makes", "is step 16's", "step 16 (portability)"} {
			assert.NotContains(t, string(body), promise, path)
		}
		return nil
	}))
}
