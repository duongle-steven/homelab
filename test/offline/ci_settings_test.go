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

// The golden path's settings step (platform/ci/files/settings.sh): a repository chooses only context, containerfile and
// image in .ci.yaml (on a publishing run only the repository's own name); anything else, or a value that leaves the
// repository or names another image, fails the run; only a
// push to the default branch publishes (pushes, SBOM, signature), never a pull request or another branch
func TestCISettings(t *testing.T) {
	script := filepath.Join(repo.Root(), "platform", "ci", "files", "settings.sh")
	// links are made in the checkout before it runs: name to target
	var links map[string]string
	containerfile := "FROM scratch\n"
	run := func(t *testing.T, ciYAML string, files []string, env ...string) (map[string]string, error) {
		src := t.TempDir()
		for name, target := range links {
			require.NoError(t, os.Symlink(target, filepath.Join(src, name)))
		}
		out := t.TempDir()
		for _, f := range files {
			require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(src, f)), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(src, f), []byte(containerfile), 0o600))
		}
		if ciYAML != "" {
			require.NoError(t, os.WriteFile(filepath.Join(src, ".ci.yaml"), []byte(ciYAML), 0o600))
		}
		cmd := exec.Command("sh", script)
		cmd.Env = append(os.Environ(), append([]string{"SRC=" + src, "OUT=" + out, "REPO=ci/site", "EVENT=push",
			"REF=refs/heads/main", "DEFAULT_BRANCH=main"}, env...)...)
		combined, err := cmd.CombinedOutput()
		if err != nil {
			return nil, &exec.ExitError{Stderr: combined}
		}
		got := map[string]string{}
		for _, k := range []string{"build", "publish", "cache", "context", "containerfile", "image"} {
			b, err := os.ReadFile(filepath.Join(out, k))
			require.NoError(t, err, k)
			got[k] = strings.TrimSpace(string(b))
		}
		return got, nil
	}

	got, err := run(t, "", []string{"Dockerfile"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"build": "true", "publish": "true", "cache": "false", "context": ".", "containerfile": "Dockerfile", "image": "site"}, got)

	got, err = run(t, "", []string{"Containerfile", "Dockerfile"})
	require.NoError(t, err)
	assert.Equal(t, "Containerfile", got["containerfile"], "Containerfile first")

	got, err = run(t, "context: web\ncontainerfile: web/Containerfile\nimage: site\n", []string{"web/Containerfile"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"build": "true", "publish": "true", "cache": "false", "context": "web", "containerfile": "web/Containerfile", "image": "site"}, got)

	// A run that publishes signs what it pushes with the CI's key, which Kargo's verify trusts: any image name but the
	// repository's own would let a new repository publish another app's image (image: blog), signed, and see it
	// promoted (the app delivery review). A build that publishes nothing may name it freely
	_, err = run(t, "image: blog\n", []string{"Dockerfile"})
	assert.Error(t, err, "a publishing run named another repository's image")
	got, err = run(t, "image: site-web\n", []string{"Dockerfile"}, "EVENT=pull_request", "REF=feature")
	require.NoError(t, err)
	assert.Equal(t, "site-web", got["image"])

	got, err = run(t, "", nil)
	require.NoError(t, err)
	assert.Equal(t, "false", got["build"], "nothing to build is not a failure")

	for name, env := range map[string][]string{
		"pull request":  {"EVENT=pull_request", "REF=feature"},
		"other branch":  {"REF=refs/heads/feature"},
		"tag-like ref":  {"REF=refs/tags/main"},
		"prefix branch": {"REF=refs/heads/mainline"},
	} {
		got, err := run(t, "", []string{"Dockerfile"}, env...)
		require.NoError(t, err, name)
		assert.Equal(t, "false", got["publish"], name)
		assert.Equal(t, "true", got["build"], name)
	}

	for name, ciYAML := range map[string]string{
		"unknown key":         "image: site\nprivileged: true\n",
		"not YAML":            "image: [site\n",
		"not a map":           "- site\n",
		"image path":          "image: ../other\n",
		"image registry":      "image: evil.io/site\n",
		"image upper":         "image: Site\n",
		"context outside":     "context: ../\n",
		"context absolute":    "context: /etc\n",
		"containerfile out":   "containerfile: ../Dockerfile\n",
		"containerfile none":  "containerfile: Missing\n",
		"context not a value": "context: {a: b}\n",
	} {
		_, err := run(t, ciYAML, []string{"Dockerfile"})
		assert.Error(t, err, name)
	}

	// Only a Containerfile that keeps directories between builds gets the cache steps
	for content, want := range map[string]string{
		"FROM a\nRUN --mount=type=cache,target=/c true\n":                      "true",
		"FROM a\nRUN --mount=id=x,type=cache,target=/c true\n":                 "true",
		"FROM a\nRUN --network=none \\\n  --mount=target=/c,type=cache true\n": "true",
		"FROM a\n# RUN --mount=type=cache,target=/c true\nRUN true\n":          "false",
		"FROM a\nRUN --mount=type=bind,source=x,target=/c echo type=cache\n":   "false",
	} {
		containerfile = content
		got, err := run(t, "", []string{"Containerfile"})
		require.NoError(t, err, content)
		assert.Equal(t, want, got["cache"], content)
	}
	containerfile = "FROM scratch\n"

	// sign.sh writes the paths into its provenance's JSON: a quote there would fail the attestation after the image was
	// signed, so paths hold plain characters only, even when the file exists (10f)
	for name, f := range map[string]string{"quote": `we"b/Containerfile`, "space": "we b/Containerfile", "backslash": `we\b/Containerfile`} {
		_, err := run(t, "containerfile: '"+f+"'\n", []string{f})
		if assert.Error(t, err, name) {
			assert.Contains(t, string(err.(*exec.ExitError).Stderr), "has a character other than", name)
		}
	}

	// A symlink stays inside the repository too
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "Containerfile"), []byte("FROM scratch\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "ci.yaml"), []byte("image: site\n"), 0o600))
	for name, tc := range map[string]struct {
		links  map[string]string
		ciYAML string
	}{
		"context":               {map[string]string{"web": outside}, "context: web\n"},
		"containerfile":         {map[string]string{"Other": filepath.Join(outside, "Containerfile")}, "containerfile: Other\n"},
		"default containerfile": {map[string]string{"Containerfile": filepath.Join(outside, "Containerfile")}, ""},
		".ci.yaml":              {map[string]string{".ci.yaml": filepath.Join(outside, "ci.yaml")}, ""},
	} {
		links = tc.links
		_, err := run(t, tc.ciYAML, []string{"Dockerfile"})
		if assert.Error(t, err, name) {
			assert.Contains(t, string(err.(*exec.ExitError).Stderr), "leaves the repository", name)
		}
	}
	links = map[string]string{"web": "app"}
	got, err = run(t, "context: web\n", []string{"app/Containerfile"})
	require.NoError(t, err)
	assert.Equal(t, "web/Containerfile", got["containerfile"], "a symlink inside it is fine")
}
