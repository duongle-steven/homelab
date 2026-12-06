package offline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/duongle-steven/homelab/test/internal/repo"
)

// Every deferred minor names the step that handles it, or a condition in one: "any" waited for a cleanup nobody
// scheduled (decided 2026-12-05)
func TestDeferredMinorsNameAStep(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(repo.Root(), "docs/superpowers/deferred-minors.md"))
	require.NoError(t, err)
	rows := 0
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| From ") || strings.HasPrefix(line, "|---") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		when := strings.TrimSpace(cells[len(cells)-1])
		rows++
		assert.NotEmpty(t, when, "a row with no step: %s", line)
		assert.NotRegexp(t, `(?i)^any\b`, when, "a row owned by any: %.120s", line)
	}
	assert.Positive(t, rows, "no row read: the table's layout changed")
}
