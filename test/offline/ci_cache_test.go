package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The golden path's build cache (files/build.sh, files/cache.sh): a publishing build leaves the directories of
// RUN --mount=type=cache in one file, which goes to zot as it is and comes back for the next build; a pull request reads
// it and leaves nothing; without a cache, or with a broken one, the build still runs
func TestCIBuildCache(t *testing.T) {
	files := filepath.Join(repo.Root(), "platform", "ci", "files")
	registry := t.TempDir()
	bin := t.TempDir()
	// Buildah: a build appends its commit to a file in the first cache mount. Skopeo: keeps the layout it is given and
	// answers it as dir: does, each blob named by its digest
	for name, fake := range map[string]string{
		"buildah": `#!/bin/sh
case "$*" in *" build "*)
  [ -z "$FAIL_BUILD" ] || exit 1
  if [ -n "$MOUNTS" ]; then mkdir -p "$CACHE_ROOT/buildah-cache-0/a" && echo "$SHA" >>"$CACHE_ROOT/buildah-cache-0/a/builds"; fi
  # Cargo compares times: the sources must be newer than the cache that came back
  [ -z "$(find "$WORK/src" -type f ! -newer "$CACHE_ROOT/started")" ] || { echo "old sources"; exit 1; }
  [ -z "$UNREADABLE" ] || { echo x >"$CACHE_ROOT/buildah-cache-0/a/closed"; chmod 000 "$CACHE_ROOT/buildah-cache-0/a/closed"; } ;;
esac
`,
		"skopeo": `#!/bin/sh
[ "$1" = login ] && { [ "$(cat)" = secret ]; exit; }
for a; do last2=$last; last=$a; done
case "$last2 $last" in
"oci:"*" docker://registry.example.org/cache/"*:latest)
  from=${last2#oci:}; name=${last#docker://registry.example.org/cache/}
  rm -rf "$REGISTRY/$name"; cp -r "${from%:cache}" "$REGISTRY/$name" ;;
"docker://registry.example.org/cache/"*" dir:"*)
  from=$REGISTRY/${last2#docker://registry.example.org/cache/}
  [ -d "$from" ] || { echo "manifest unknown" >&2; exit 1; }
  mkdir -p "${last#dir:}"; cp "$from"/blobs/sha256/* "${last#dir:}/"
  m=$(sed 's/.*"digest":"sha256:\([0-9a-f]*\)".*/\1/' "$from/index.json"); mv "${last#dir:}/$m" "${last#dir:}/manifest.json" ;;
*) echo "unexpected: $*" >&2; exit 1 ;;
esac
`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte(fake), 0o755))
	}

	// run is one run of the pipeline on a volume and a build container of its own; it returns the build's view of its
	// mount and what the steps printed
	run := func(t *testing.T, repository, sha string, env ...string) (string, string, error) {
		work, root := t.TempDir(), t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(work, "src"), 0o755))
		// A source cloned long before the cache was made
		source := filepath.Join(work, "src", "main.rs")
		require.NoError(t, os.WriteFile(source, nil, 0o600))
		past := time.Now().Add(-time.Hour)
		require.NoError(t, os.Chtimes(source, past, past))
		require.NoError(t, os.WriteFile(filepath.Join(root, "started"), nil, 0o600))
		require.NoError(t, os.Chtimes(filepath.Join(root, "started"), past.Add(time.Minute), past.Add(time.Minute)))
		publish := "true"
		for _, e := range env {
			if e == "PUBLISH=false" {
				publish = "false"
			}
		}
		log := ""
		step := func(script string, extra ...string) error {
			cmd := exec.Command("sh", "-c", script)
			cmd.Env = append(os.Environ(), append([]string{"PATH=" + bin + ":" + os.Getenv("PATH"), "WORK=" + work, "CACHE_ROOT=" + root,
				"REGISTRY=" + registry, "DOMAIN=example.org", "REPO=ci/" + repository, "IMAGE=other", "SHA=" + sha, "CONTEXT=.", "CONTAINERFILE=Containerfile",
				"PUBLISH=true", "CACHE=true", "MOUNTS=1", "REGISTRY_USERNAME=ci", "REGISTRY_PASSWORD=secret"}, append(env, extra...)...)...)
			out, err := cmd.CombinedOutput()
			log += string(out)
			return err
		}
		cache := ". " + filepath.Join(files, "zot-login.sh") + "; . " + filepath.Join(files, "cache.sh")
		require.NoError(t, step(cache, "MODE=fetch"), log)
		if err := step(". " + filepath.Join(files, "build.sh")); err != nil {
			return "", log, err
		}
		left, _ := filepath.Glob(filepath.Join(work, "cache.tgz*"))
		if publish == "true" {
			require.NoError(t, step(cache, "MODE=save"), log)
		} else {
			assert.Empty(t, left, "a run that does not publish left a cache")
		}
		builds, _ := os.ReadFile(filepath.Join(root, "buildah-cache-0", "a", "builds"))
		return string(builds), log, nil
	}

	builds, log, err := run(t, "site", "one")
	require.NoError(t, err, log)
	assert.Equal(t, "one\n", builds)
	assert.Contains(t, log, "none to fetch, the build starts empty")

	builds, log, err = run(t, "site", "pr", "PUBLISH=false")
	require.NoError(t, err, log)
	assert.Equal(t, "one\npr\n", builds, "a pull request starts from the default branch's cache")

	builds, log, err = run(t, "site", "two")
	require.NoError(t, err, log)
	assert.Equal(t, "one\ntwo\n", builds, "and leaves nothing in it")

	builds, log, err = run(t, "blog", "x")
	require.NoError(t, err, log)
	assert.Equal(t, "x\n", builds, "each repository has its own, whatever image it names")

	// Too large, unpacked, compressed or for what is left of the volume: the next build starts from nothing
	for _, limit := range []string{"CACHE_LIMIT_MB=0", "CACHE_PACKED_LIMIT_MB=-1", "CACHE_SPARE_MB=99999999999"} {
		_, log, err = run(t, "site", "three", limit)
		require.NoError(t, err, log)
		assert.Contains(t, log, "the next build starts empty", limit)
		builds, log, err = run(t, "site", "four")
		require.NoError(t, err, log)
		assert.Equal(t, "four\n", builds, limit)
		assert.NotContains(t, log, "starting without it", limit)
	}

	// A cache tar could not read whole is not kept: the last good one stays
	_, log, err = run(t, "site", "five", "UNREADABLE=1")
	require.NoError(t, err, log)
	assert.Contains(t, log, "could not be packed")
	builds, log, err = run(t, "site", "six", "PUBLISH=false")
	require.NoError(t, err, log)
	assert.Equal(t, "four\nsix\n", builds)

	// A Containerfile whose mounts were never used leaves none
	_, log, err = run(t, "plain", "x", "MOUNTS=")
	require.NoError(t, err, log)
	assert.Contains(t, log, "the build left none")
	assert.NoDirExists(t, filepath.Join(registry, "plain:latest"))

	// A file that does not unpack, and a manifest that is no cache: the build runs without it
	work, root := t.TempDir(), t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(work, "src"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(work, "cache.tgz"), []byte("not a cache"), 0o600))
	cmd := exec.Command("sh", filepath.Join(files, "build.sh"))
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "WORK="+work, "CACHE_ROOT="+root, "DOMAIN=example.org", "IMAGE=site", "SHA=five",
		"CONTEXT=.", "CONTAINERFILE=Containerfile", "PUBLISH=false", "CACHE=true", "MOUNTS=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Contains(t, string(out), "does not unpack, starting without it")
	require.NoError(t, os.WriteFile(filepath.Join(registry, "site:latest", "index.json"), []byte(`{"manifests":[{"digest":"sha256:0"}]}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(registry, "site:latest", "blobs", "sha256", "0"), []byte(`{"layers":[]}`), 0o600))
	builds, log, err = run(t, "site", "six", "PUBLISH=false")
	require.NoError(t, err, log)
	assert.Equal(t, "six\n", builds)
	assert.Contains(t, log, "is not a cache")

	// A failed build fails the step and leaves nothing to save
	_, log, err = run(t, "site", "seven", "FAIL_BUILD=1")
	assert.Error(t, err, log)
}
