package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withGenerators(t *testing.T, g ...Generator) {
	t.Helper()
	saved := Generators
	Generators = g
	t.Cleanup(func() { Generators = saved })
}

func TestCheckReportsStaleMissingAndExtra(t *testing.T) {
	root := t.TempDir()
	withGenerators(t, func(string) ([]Page, error) {
		return []Page{{Path: "docs/reference/generated/a.md", Content: []byte("x")}}, nil
	})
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

func TestTableEscapes(t *testing.T) {
	got := table([]string{"a"}, [][]string{{"x|y\nz"}})
	if !strings.Contains(got, `x\|y z`) {
		t.Fatalf("got %q", got)
	}
}
