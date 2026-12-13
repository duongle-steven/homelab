package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"golang.org/x/image/draw"
)

const (
	// IconsDir holds one PNG per Glance entry, named by its host, served to kaniop inside the cluster
	// (platform/kanidm/templates/icons.yaml): kaniop sets each OAuth2 client's image from it without reaching the
	// internet
	IconsDir = "platform/kanidm/icons"
	// dashboardIcons is dashboard-icons' PNG folder at a fixed commit: bump it by hand, then run lab catalog generate
	dashboardIcons = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons@a3b1928ca23eb004d33577c7473474aeb0d58bef/png/"
	sourcesFile    = "sources.yaml"
	// maxIcon is Kanidm's limit on an OAuth2 client's image
	maxIcon = 256 * 1024
	// iconSize is the side an icon is scaled to fit: Kanidm shows it at about that size, and every icon together must
	// fit one ConfigMap (1 MiB, base64 included)
	iconSize = 128
)

// Fetch downloads an icon; tests replace it
var Fetch = func(url string) ([]byte, error) {
	client := http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url) //#nosec G107 -- the URLs are the repository's own icon sources, reviewed in git
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxIcon+1))
}

type iconSource struct {
	URL    string `yaml:"url"`
	SHA256 string `yaml:"sha256"`
}

// iconURL is where an entry's icon comes from: a URL as it is, a dashboard-icons name as its PNG
func iconURL(icon string) string {
	if strings.HasPrefix(icon, "https://") || strings.HasPrefix(icon, "http://") {
		return icon
	}
	return dashboardIcons + strings.TrimSuffix(strings.TrimSuffix(icon, ".svg"), ".png") + ".png"
}

// wantedIcons maps each Glance entry's host to its icon's source; an icon the app serves itself (a templated URL)
// is left out
func wantedIcons(root string) (map[string]string, error) {
	entries, err := readEntries(root)
	if err != nil {
		return nil, err
	}
	want := map[string]string{}
	for _, e := range entries {
		if e.Group == "" || strings.Contains(e.Icon, "{{") {
			continue
		}
		want[e.Host] = iconURL(e.Icon)
	}
	return want, nil
}

func readSources(root string) (map[string]iconSource, error) {
	sources := map[string]iconSource{}
	raw, err := os.ReadFile(filepath.Join(root, IconsDir, sourcesFile))
	if os.IsNotExist(err) {
		return sources, nil
	}
	if err != nil {
		return nil, err
	}
	return sources, yaml.Unmarshal(raw, &sources)
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// checkIcon refuses what Kanidm would not take, and anything but PNG (an SVG can carry a script)
func checkIcon(url string, b []byte) error {
	if len(b) > maxIcon {
		return fmt.Errorf("icon %s is over Kanidm's %d bytes", url, maxIcon)
	}
	if !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		return fmt.Errorf("icon %s is not a PNG", url)
	}
	return nil
}

// writeIcons downloads each icon whose source changed or whose file is missing or altered, removes the icons no
// entry names, and records every source with its sha256
func writeIcons(root string) error {
	want, err := wantedIcons(root)
	if err != nil {
		return err
	}
	have, err := readSources(root)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, IconsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil { //#nosec G301 -- a repository directory of public icons
		return err
	}
	sources := map[string]iconSource{}
	for host, url := range want {
		file := filepath.Join(dir, host+".png")
		if old, ok := have[host]; ok && old.URL == url {
			if b, err := os.ReadFile(file); err == nil && sum(b) == old.SHA256 { //#nosec G304 -- a file of the repository's icons directory
				sources[host] = old
				continue
			}
		}
		b, err := Fetch(url)
		if err != nil {
			return fmt.Errorf("icon for %s: %w", host, err)
		}
		if err := checkIcon(url, b); err != nil {
			return err
		}
		if b, err = scale(b); err != nil {
			return fmt.Errorf("icon %s: %w", url, err)
		}
		if err := os.WriteFile(file, b, 0o644); err != nil { //#nosec G306 -- a public icon committed to git
			return err
		}
		sources[host] = iconSource{URL: url, SHA256: sum(b)}
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil {
		return err
	}
	for _, file := range files {
		if _, ok := want[strings.TrimSuffix(filepath.Base(file), ".png")]; !ok {
			if err := os.Remove(file); err != nil {
				return err
			}
		}
	}
	return os.WriteFile(filepath.Join(dir, sourcesFile), sourcesYAML(sources), 0o644) //#nosec G306 -- public data committed to git
}

func sourcesYAML(sources map[string]iconSource) []byte {
	hosts := make([]string, 0, len(sources))
	for host := range sources {
		hosts = append(hosts, host)
	}
	slices.Sort(hosts)
	var b strings.Builder
	b.WriteString("# Generated by lab catalog generate: each Glance entry's icon by host, its source and its sha256\n")
	for _, host := range hosts {
		fmt.Fprintf(&b, "%s:\n  url: %s\n  sha256: %s\n", host, sources[host].URL, sources[host].SHA256)
	}
	return []byte(b.String())
}

// staleIcons lists, offline, the icon files that differ from what generate would keep
func staleIcons(root string) ([]string, error) {
	want, err := wantedIcons(root)
	if err != nil {
		return nil, err
	}
	have, err := readSources(root)
	if err != nil {
		return nil, err
	}
	var stale []string
	sourcesStale := len(have) != len(want)
	for host, url := range want {
		if have[host].URL != url {
			sourcesStale = true
		}
		b, err := os.ReadFile(filepath.Join(root, IconsDir, host+".png")) //#nosec G304 -- a file of the repository's icons directory
		if err != nil || sum(b) != have[host].SHA256 {
			stale = append(stale, IconsDir+"/"+host+".png")
		}
	}
	if sourcesStale {
		stale = append(stale, IconsDir+"/"+sourcesFile)
	}
	files, err := filepath.Glob(filepath.Join(root, IconsDir, "*.png"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if _, ok := want[strings.TrimSuffix(filepath.Base(file), ".png")]; !ok {
			stale = append(stale, IconsDir+"/"+filepath.Base(file))
		}
	}
	return stale, nil
}

// scale re-encodes an icon to fit iconSize, its shape kept (it also drops whatever else the file carried)
func scale(b []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	size := src.Bounds().Size()
	w, h := iconSize, iconSize
	if size.X > size.Y {
		h = max(1, size.Y*iconSize/size.X)
	} else {
		w = max(1, size.X*iconSize/size.Y)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
