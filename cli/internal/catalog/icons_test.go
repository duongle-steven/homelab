package catalog

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	imagepng "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pngOf is a 512 by 256 PNG of one colour drawn from name, distinct per name
func pngOf(name string) []byte {
	h := sha256.Sum256([]byte(name))
	img := image.NewRGBA(image.Rect(0, 0, 512, 256))
	for x := range 512 {
		for y := range 256 {
			img.Set(x, y, color.RGBA{h[0], h[1], h[2], 255})
		}
	}
	var b bytes.Buffer
	if err := imagepng.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// fakeFetch serves pngOf(url) for every URL and counts the calls
func fakeFetch(t *testing.T) *int {
	t.Helper()
	calls := 0
	old := Fetch
	Fetch = func(url string) ([]byte, error) {
		calls++
		return pngOf(url), nil
	}
	t.Cleanup(func() { Fetch = old })
	return &calls
}

// Each Glance entry's icon is downloaded once, by host, from dashboard-icons at its pinned commit (PNG, not SVG)
func TestIconsDownloaded(t *testing.T) {
	fakeFetch(t)
	root := fixture(t)
	must(t, Write(root))

	want := dashboardIcons + "jellyfin.png"
	have, err := os.ReadFile(filepath.Join(root, IconsDir, "media.png"))
	must(t, err)
	img, err := imagepng.Decode(bytes.NewReader(have))
	must(t, err)
	// Scaled to fit 128 pixels, its shape kept: Kanidm shows it at about that size, and a ConfigMap holds at most 1 MiB
	if size := img.Bounds().Size(); size != image.Pt(128, 64) {
		t.Errorf("media.png is %v, not 128x64", size)
	}
	h := sha256.Sum256([]byte(want))
	if r, g, b, _ := img.At(64, 32).RGBA(); uint8(r>>8) != h[0] || uint8(g>>8) != h[1] || uint8(b>>8) != h[2] {
		t.Errorf("media.png is not %s", want)
	}
	for _, host := range []string{"requests", "auth"} {
		if _, err := os.Stat(filepath.Join(root, IconsDir, host+".png")); err != nil {
			t.Errorf("%s.png: %v", host, err)
		}
	}
	sources, err := os.ReadFile(filepath.Join(root, IconsDir, "sources.yaml"))
	must(t, err)
	contains(t, string(sources), "url: "+want)
	contains(t, string(sources), "sha256: ")
	must(t, Check(root))
}

// An icon already there with the same source is not downloaded again
func TestIconsKept(t *testing.T) {
	calls := fakeFetch(t)
	root := fixture(t)
	must(t, Write(root))
	first := *calls
	must(t, Write(root))
	if *calls != first {
		t.Errorf("%d downloads on the second run", *calls-first)
	}
}

// The check is offline: a changed icon, a changed source or a file left over is stale
func TestIconCheckReportsDrift(t *testing.T) {
	fakeFetch(t)
	root := fixture(t)
	must(t, Write(root))

	must(t, os.WriteFile(filepath.Join(root, IconsDir, "media.png"), pngOf("other"), 0o644))
	errorContains(t, Check(root), IconsDir+"/media.png")
	must(t, Write(root))

	must(t, os.WriteFile(filepath.Join(root, "apps/media.yaml"),
		[]byte(strings.Replace(media, "icon: jellyfin.svg", "icon: plex.svg", 1)), 0o644))
	Fetch = func(string) ([]byte, error) { return nil, fmt.Errorf("the check must not download") }
	errorContains(t, Check(root), IconsDir+"/sources.yaml")

	fakeFetch(t)
	must(t, Write(root))
	must(t, os.WriteFile(filepath.Join(root, IconsDir, "gone.png"), pngOf("gone"), 0o644))
	errorContains(t, Check(root), IconsDir+"/gone.png")
	must(t, Write(root))
	if _, err := os.Stat(filepath.Join(root, IconsDir, "gone.png")); err == nil {
		t.Errorf("generate keeps an icon no entry names")
	}
}

// Only PNG is kept (an SVG can carry a script), and no source over the download cap
func TestIconRefused(t *testing.T) {
	for name, body := range map[string][]byte{
		"svg":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"large": append(pngOf("x"), make([]byte, 2*1024*1024)...),
	} {
		t.Run(name, func(t *testing.T) {
			root := fixture(t)
			Fetch = func(string) ([]byte, error) { return body, nil }
			errorContains(t, Write(root), "icon")
		})
	}
}

// An icon the app serves itself (a templated URL) is not downloaded
func TestIconTemplatedSkipped(t *testing.T) {
	calls := fakeFetch(t)
	root := repo(t, map[string]string{
		"apps/glance.yaml": glance,
		"platform/identity/Chart.yaml": strings.Replace(identity, "homelab/icon: kanidm.svg",
			`homelab/icon: "https://auth.{{ .Values.global.baseDomain }}/logo.svg"`, 1),
	})
	must(t, Write(root))
	if *calls != 0 {
		t.Errorf("%d downloads for a templated icon", *calls)
	}
	must(t, Check(root))
}

// A download is judged before it is decoded: a small file that declares a huge image, an http:// source and a source
// over the download cap are refused; a large source whose 128-pixel copy fits Kanidm's limit is kept
func TestIconDownloadLimits(t *testing.T) {
	huge := func() []byte {
		var b bytes.Buffer
		must(t, imagepng.Encode(&b, image.NewRGBA(image.Rect(0, 0, 5000, 1))))
		return b.Bytes()
	}()
	t.Run("pixels", func(t *testing.T) {
		root := fixture(t)
		Fetch = func(string) ([]byte, error) { return huge, nil }
		errorContains(t, Write(root), "pixels")
	})
	t.Run("http", func(t *testing.T) {
		root := fixture(t)
		must(t, os.WriteFile(filepath.Join(root, "apps/media.yaml"),
			[]byte(strings.Replace(media, "icon: jellyfin.svg", "icon: http://example.com/a.png", 1)), 0o644))
		errorContains(t, Write(root), "https")
	})
	t.Run("large source kept", func(t *testing.T) {
		root := fixture(t)
		big := pngOf("big")
		big = append(big[:len(big)-12], append(make([]byte, 300*1024), big[len(big)-12:]...)...)
		Fetch = func(string) ([]byte, error) { return big, nil }
		// the padding breaks the PNG's checksum: what matters is that the size alone is not the refusal
		if err := Write(root); err != nil && strings.Contains(err.Error(), "over") {
			t.Errorf("a 300 KiB source refused for its size: %v", err)
		}
	})
}

// Two Glance entries on one host would share one icon file: refused
func TestIconDuplicateHost(t *testing.T) {
	root := fixture(t)
	must(t, os.WriteFile(filepath.Join(root, "apps/more.yaml"), []byte(strings.Replace(strings.Replace(media,
		"requests.{{", "other.{{", 1), "name: Requests", "name: Other", 1)), 0o644))
	errorContains(t, Write(root), "media")
}

// A broken sources.yaml names itself
func TestIconSourcesBroken(t *testing.T) {
	root := fixture(t)
	must(t, Write(root))
	must(t, os.WriteFile(filepath.Join(root, IconsDir, "sources.yaml"), []byte(":\n- ["), 0o644))
	errorContains(t, Check(root), "sources.yaml")
}

// A file committed by hand whose recorded sha256 was edited to match is still judged: a PNG Kanidm takes, at most 128
// pixels a side (what generate writes)
func TestIconCheckJudgesCommittedFiles(t *testing.T) {
	fakeFetch(t)
	root := fixture(t)
	must(t, Write(root))
	for _, b := range [][]byte{pngOf("x"), []byte("<svg/>")} {
		must(t, os.WriteFile(filepath.Join(root, IconsDir, "media.png"), b, 0o644))
		sources := filepath.Join(root, IconsDir, sourcesFile)
		raw, err := os.ReadFile(sources)
		must(t, err)
		have, err := readSources(root)
		must(t, err)
		must(t, os.WriteFile(sources, []byte(strings.Replace(string(raw), have["media"].SHA256, sum(b), 1)), 0o644))
		errorContains(t, Check(root), IconsDir+"/media.png")
		must(t, Write(root))
	}
}
