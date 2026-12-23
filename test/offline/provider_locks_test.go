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

// Each unit's provider lock file holds the version its module pins: Renovate bumps only the module, and tofu init then
// refuses the unit at the next deploy
func TestProviderLocksMatchTheModules(t *testing.T) {
	module := regexp.MustCompile(`source\s*=\s*"\$\{find_in_parent_folders\("_modules"\)\}//([a-z0-9-]+)"`)
	pinned := regexp.MustCompile(`source\s*=\s*"([A-Za-z0-9-]+/[A-Za-z0-9-]+)"\s+version\s*=\s*"([^"]+)"`)
	locked := regexp.MustCompile(`(?m)^provider "registry\.opentofu\.org/([^"]+)" \{\s+version\s*=\s*"([^"]+)"`)

	units, err := filepath.Glob(filepath.Join(repo.Root(), "infra/*/*/terragrunt.hcl"))
	require.NoError(t, err)
	checked := 0
	for _, unit := range units {
		name, err := filepath.Rel(repo.Root(), filepath.Dir(unit))
		require.NoError(t, err)
		body, err := os.ReadFile(unit)
		require.NoError(t, err)
		source := module.FindSubmatch(body)
		if !assert.NotNil(t, source, "%s: no module source found", name) {
			continue
		}
		want := map[string]string{}
		files, err := filepath.Glob(filepath.Join(repo.Root(), "infra/_modules", string(source[1]), "*.tf"))
		require.NoError(t, err)
		for _, file := range files {
			tf, err := os.ReadFile(file)
			require.NoError(t, err)
			for _, m := range pinned.FindAllSubmatch(tf, -1) {
				want[strings.ToLower(string(m[1]))] = string(m[2])
			}
		}
		if len(want) == 0 {
			continue
		}
		lock, err := os.ReadFile(filepath.Join(filepath.Dir(unit), ".terraform.lock.hcl"))
		if !assert.NoError(t, err, "%s: no lock file", name) {
			continue
		}
		got := map[string]string{}
		for _, m := range locked.FindAllSubmatch(lock, -1) {
			got[string(m[1])] = string(m[2])
		}
		assert.Equal(t, want, got, "%s: refresh its .terraform.lock.hcl (scripts/lock-providers)", name)
		checked++
	}
	assert.Greater(t, checked, 5, "the units' modules pin providers")
}
