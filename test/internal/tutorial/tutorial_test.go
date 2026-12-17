package tutorial

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func snippet(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "tutorial", "checks", "1-x")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "offline-1.sh"), []byte(body), 0o644))
	return root
}

func TestLoadReadsExpectLines(t *testing.T) {
	root := snippet(t, "echo hello\n# expect: hello\n# expect: world\n")
	checks, err := Load(root, "offline")
	require.NoError(t, err)
	require.Len(t, checks, 1)
	assert.Equal(t, "docs/tutorial/checks/1-x/offline-1.sh", checks[0].Path)
	assert.Equal(t, []string{"hello", "world"}, checks[0].Expect)
}

func TestLoadRefusesNoExpect(t *testing.T) {
	root := snippet(t, "echo hello\n")
	_, err := Load(root, "offline")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "offline-1.sh")
}

func run(t *testing.T, body string) error {
	root := snippet(t, body)
	checks, err := Load(root, "offline")
	require.NoError(t, err)
	_, err = Run(context.Background(), root, checks[0])
	return err
}

func TestRunPasses(t *testing.T) {
	assert.NoError(t, run(t, "echo hello world\n# expect: hello\n# expect: world\n"))
}

func TestRunFailsOnMissingText(t *testing.T) {
	err := run(t, "echo hello\n# expect: world\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "world")
}

func TestRunFailsOnExit(t *testing.T) {
	assert.Error(t, run(t, "echo hello; false\n# expect: hello\n"))
}

func TestChapters(t *testing.T) {
	root := snippet(t, "echo a\n# expect: a\n")
	chapters, err := Chapters(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"1-x"}, chapters)
}
