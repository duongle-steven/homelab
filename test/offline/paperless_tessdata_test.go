package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongle-steven/homelab/test/internal/render"
)

// paperless's initContainer tessdata runs again at every restart of the pod's sandbox (a node restart, a power cut)
// while its emptyDir keeps what the last run copied: the copies of read-only files (the Vietnamese model is 0444 in
// its image) must not stop it (#226 crash-looped after the sandbox's power cut)
func TestPaperlessTessdataRunsTwice(t *testing.T) {
	command := strings.TrimSpace(render.Yq(t, "apps/paperless.yaml", "prod",
		`select(.kind == "Deployment") | .spec.template.spec.initContainers[] | select(.name == "tessdata") | .command[2]`))
	require.NotEmpty(t, command)

	root := t.TempDir()
	models, vie, out := filepath.Join(root, "models"), filepath.Join(root, "vie"), filepath.Join(root, "tessdata")
	for _, dir := range []string{models, vie, out} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(models, "eng.traineddata"), []byte("eng"), 0o444))
	require.NoError(t, os.WriteFile(filepath.Join(vie, "vie.traineddata"), []byte("vie"), 0o444))
	t.Cleanup(func() { _ = exec.Command("chmod", "-R", "u+w", root).Run() })

	local := strings.NewReplacer("/usr/share/tesseract-ocr/5/tessdata", models, "/vie/", vie+"/", "/tessdata/", out+"/").Replace(command)
	for run := 1; run <= 2; run++ {
		got, err := exec.Command("sh", "-c", local).CombinedOutput()
		require.NoError(t, err, "run %d: %s", run, got)
	}
	for _, name := range []string{"eng.traineddata", "vie.traineddata"} {
		_, err := os.Stat(filepath.Join(out, name))
		require.NoError(t, err)
	}
}
