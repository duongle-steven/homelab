// Package tutorial loads and runs the tutorial's "check yourself" snippets (docs/tutorial/checks/<chapter>/): bash
// scripts whose "# expect: <text>" lines name text their output must contain. test/offline runs the offline ones,
// test/e2e each chapter's sandbox ones.
package tutorial

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Dir holds one directory per chapter, named like its page (docs/tutorial/<chapter>.md)
const Dir = "docs/tutorial/checks"

const expectPrefix = "# expect: "

// Check is one snippet: its path relative to the repository root and the texts its output must contain
type Check struct {
	Path   string
	Expect []string
}

// Load returns every chapter's snippets of kind ("offline" or "sandbox"), sorted by path; a snippet with no
// "# expect:" line is an error, since nothing would check its output
func Load(root, kind string) ([]Check, error) {
	files, err := filepath.Glob(filepath.Join(root, Dir, "*", kind+"-*.sh"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var checks []Check
	for _, f := range files {
		rel, err := filepath.Rel(root, f)
		if err != nil {
			return nil, err
		}
		body, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		c := Check{Path: filepath.ToSlash(rel)}
		scanner := bufio.NewScanner(bytes.NewReader(body))
		for scanner.Scan() {
			if text, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), expectPrefix); ok {
				c.Expect = append(c.Expect, strings.TrimSpace(text))
			}
		}
		if len(c.Expect) == 0 {
			return nil, fmt.Errorf("%s: no %q line", c.Path, strings.TrimSpace(expectPrefix))
		}
		checks = append(checks, c)
	}
	return checks, nil
}

// Run runs a snippet with bash in root, with the caller's environment, and returns its combined output; it fails on
// a non-zero exit (an error message may well contain the expected text) and on the first expected text missing
func Run(ctx context.Context, root string, c Check) (string, error) {
	cmd := exec.CommandContext(ctx, "bash", "-euo", "pipefail", c.Path)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s: %w", c.Path, err)
	}
	for _, text := range c.Expect {
		if !strings.Contains(string(out), text) {
			return string(out), fmt.Errorf("%s: output lacks %q", c.Path, text)
		}
	}
	return string(out), nil
}

// Chapters lists the chapters that have snippets, sorted
func Chapters(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, Dir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}
