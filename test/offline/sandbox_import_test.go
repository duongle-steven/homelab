package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// k3d image import once reported success while the node got nothing (release 7's sandbox, 2026-12-14): the image is
// checked on the node after each import, three tries, then a failure instead of a pod waiting on ErrImageNeverPull
func TestSandboxImportImage(t *testing.T) {
	for name, c := range map[string]struct {
		onNode  string // what the node lists from the given try on
		from    int
		imports int
		fails   bool
	}{
		"there at once":        {onNode: "docker.io/library/homelab-backstage:dev", from: 1, imports: 1},
		"there the second try": {onNode: "docker.io/library/homelab-backstage:dev", from: 2, imports: 2},
		"never there":          {onNode: "docker.io/library/other:dev", from: 1, imports: 3, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			bin := t.TempDir()
			count := filepath.Join(bin, "count")
			require.NoError(t, os.WriteFile(filepath.Join(bin, "k3d"), []byte("#!/bin/sh\necho x >> "+count+"\n"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
[ "$(wc -l < `+count+`)" -ge `+string(rune('0'+c.from))+` ] && echo `+c.onNode+`
echo docker.io/library/unrelated:1
`), 0o755))
			cmd := exec.Command(repo.Root()+"/scripts/sandbox-import-image", "homelab-backstage:dev")
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if c.fails {
				assert.Error(t, err)
				assert.Contains(t, string(out), "is not on")
			} else {
				assert.NoError(t, err, string(out))
			}
			raw, err := os.ReadFile(count)
			require.NoError(t, err)
			assert.Equal(t, c.imports, strings.Count(string(raw), "x"))
		})
	}
	for _, script := range []string{"scripts/build-backstage-image", "scripts/build-lab-image"} {
		raw, err := os.ReadFile(repo.Root() + "/" + script) //#nosec G304 -- a file of the repository
		require.NoError(t, err)
		assert.Contains(t, string(raw), "scripts/sandbox-import-image", script)
		assert.NotContains(t, string(raw), "k3d image import", script)
	}
}
