package docsgen

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withGenerators(t *testing.T, g map[string]Generator) {
	t.Helper()
	saved := Generators
	Generators = g
	t.Cleanup(func() { Generators = saved })
}

func TestCheckReportsStaleMissingAndExtra(t *testing.T) {
	root := t.TempDir()
	withGenerators(t, map[string]Generator{"a": func(string) ([]Page, error) {
		return []Page{{Path: "docs/reference/generated/a.md", Content: []byte("x")}}, nil
	}})
	dir := filepath.Join(root, "docs/reference/generated")

	err := Check(root)
	if err == nil || !strings.Contains(err.Error(), "a.md") {
		t.Fatalf("missing page: want an error naming a.md, got %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "a.md") || !strings.Contains(err.Error(), "lab docs generate") {
		t.Fatalf("stale page: want an error naming a.md and lab docs generate, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "old.md"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "old.md") {
		t.Fatalf("extra page: want an error naming old.md, got %v", err)
	}

	if err := Generate(root); err != nil {
		t.Fatal(err)
	}
	if err := Check(root); err != nil {
		t.Fatalf("after generate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.md")); !os.IsNotExist(err) {
		t.Fatalf("generate left old.md: %v", err)
	}
}

// Renovate's hook regenerates only the pages read from charts: its image lacks what the others need (just)
func TestGenerateOnly(t *testing.T) {
	root := t.TempDir()
	page := func(path string) Generator {
		return func(string) ([]Page, error) { return []Page{{Path: Dir + path, Content: []byte("new")}}, nil }
	}
	withGenerators(t, map[string]Generator{"values": page("/values/x.md"), "alerts": page("/alerts.md"),
		"just": func(string) ([]Page, error) { return nil, errors.New("no just here") }})
	writeFiles(t, root, map[string]string{Dir + "/just.md": "old", Dir + "/values/gone.md": "old", Dir + "/other.md": "old"})
	if err := Generate(root, "values", "alerts"); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"/just.md": "old", "/other.md": "old", "/values/x.md": "new", "/alerts.md": "new", "/values/gone.md": ""} {
		got, _ := os.ReadFile(filepath.Join(root, Dir+file))
		if string(got) != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	if err := Generate(root, "value"); err == nil || !strings.Contains(err.Error(), "alerts, just, values") {
		t.Errorf("an unknown name lists the known ones: %v", err)
	}
	if err := Generate(root); err == nil || !strings.Contains(err.Error(), "no just here") {
		t.Errorf("without names every generator runs: %v", err)
	}
}

func TestTableEscapes(t *testing.T) {
	got := table([]string{"a"}, [][]string{{"x|y\nz"}})
	if !strings.Contains(got, `x\|y z`) {
		t.Fatalf("got %q", got)
	}
}
