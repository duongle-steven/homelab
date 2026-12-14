package offline

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func readRepoFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repo.Root(), path))
	require.NoError(t, err)
	return string(raw)
}

// The main run spreads its specs over HOMELAB_E2E_PROCS Ginkgo processes (GitHub's runner sets 3), while each alone run
// keeps one: it changes the whole sandbox (14i)
func TestE2EProcsOnlyForMain(t *testing.T) {
	justfile := readRepoFile(t, "justfile")
	var main, alone []string
	for _, line := range strings.Split(justfile, "\n") {
		if !strings.Contains(line, "test e2e --env sandbox") {
			continue
		}
		switch {
		case strings.Contains(line, `--labels "$main"`):
			main = append(main, line)
		case strings.Contains(line, `--labels "$f"`):
			alone = append(alone, line)
		}
	}
	require.Len(t, main, 1, "the main run's line")
	require.Len(t, alone, 1, "the alone runs' line")
	assert.Contains(t, main[0], `--procs "${HOMELAB_E2E_PROCS:-1}"`)
	assert.NotContains(t, alone[0], "--procs")

	action := readRepoFile(t, ".github/actions/sandbox/action.yml")
	assert.Regexp(t, regexp.MustCompile(`(?m)^\s+HOMELAB_E2E_PROCS: "3"$`), action)

	recipe := readRepoFile(t, "test/justfile")
	assert.Contains(t, recipe, `[arg("procs", long)]`)
	assert.Regexp(t, regexp.MustCompile(`if \[ "\$procs" -gt 1 \]; then args\+=\(-p --procs "\$procs"\); fi`), recipe)
}
