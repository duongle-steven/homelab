package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func scriptsRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, "scripts", name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestScriptsHeaders(t *testing.T) {
	root := scriptsRoot(t, map[string]string{
		"shell":  "#!/bin/sh\n\n# Renders a chart the way Argo CD does. More detail\n# on a second line.\nset -eu\n",
		"python": "#!/usr/bin/env python3\n\"\"\"Checks that every claim has a backup group.\n\nMore.\"\"\"\nimport os\n",
		"folded": "#!/bin/sh\n# Wakes the testbed's VMs when nixie sends\n# a magic packet\nexit 0\n",
	})
	page := scriptsPage(t, root)
	contains(t, page, "| `folded` | Wakes the testbed's VMs when nixie sends a magic packet |")
	contains(t, page, "| `python` | Checks that every claim has a backup group. |")
	contains(t, page, "| `shell` | Renders a chart the way Argo CD does. |")
	if strings.Index(page, "`folded`") > strings.Index(page, "`python`") {
		t.Error("not sorted by name")
	}
}

func TestScriptsRefuseNoHeader(t *testing.T) {
	root := scriptsRoot(t, map[string]string{
		"bare":  "#!/bin/sh\necho hi\n# not a header: code came first\n",
		"short": "#!/bin/sh\n# Does it.\nexit 0\n",
		"fine":  "#!/bin/sh\n# Prints the sandbox's status for a person.\n",
	})
	_, err := Scripts(root)
	if err == nil {
		t.Fatal("no error for scripts without a header")
	}
	for _, name := range []string{"bare", "short"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not name %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), "fine") {
		t.Errorf("error names fine: %v", err)
	}
}

func TestScriptsUsage(t *testing.T) {
	root := scriptsRoot(t, map[string]string{
		"render": "#!/bin/sh\n# Renders a component the way Argo CD does.\n# Usage: scripts/render <dir> [env]\n",
		"plain":  "#!/bin/sh\n# Prints every Application and its state.\n",
	})
	page := scriptsPage(t, root)
	contains(t, page, "| `render` | Renders a component the way Argo CD does. | scripts/render &lt;dir&gt; [env] |")
	contains(t, page, "| `plain` | Prints every Application and its state. | — |")
}

func scriptsPage(t *testing.T, root string) string {
	t.Helper()
	pages, err := Scripts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Path != "docs/reference/generated/scripts.md" {
		t.Fatalf("pages: %+v", pages)
	}
	return string(pages[0].Content)
}

func contains(t *testing.T, page, want string) {
	t.Helper()
	if !strings.Contains(page, want) {
		t.Errorf("page lacks %q:\n%s", want, page)
	}
}
