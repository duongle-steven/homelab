package docsgen

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Scripts writes scripts.md: every file in scripts/ with the first sentence of its header (the comment block right
// after the shebang, or a Python module docstring) and its Usage: line. A script whose header is missing or says less
// than four words is an error: the page would tell a reader nothing
func Scripts(root string) ([]Page, error) {
	entries, err := os.ReadDir(filepath.Join(root, "scripts"))
	if err != nil {
		return nil, err
	}
	var rows [][]string
	var missing []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, "scripts", e.Name()))
		if err != nil {
			return nil, err
		}
		header := scriptHeader(string(body))
		sentence := firstSentence(header)
		if len(strings.Fields(sentence)) < 4 {
			missing = append(missing, e.Name())
			continue
		}
		usage := "—"
		for _, line := range strings.Split(header, "\n") {
			if u, ok := strings.CutPrefix(strings.TrimSpace(line), "Usage:"); ok {
				usage = escapeAngles(strings.TrimSpace(u))
				break
			}
		}
		rows = append(rows, []string{"`" + e.Name() + "`", escapeAngles(sentence), usage})
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("scripts with no header comment saying what they do (a comment block right after the shebang): %s",
			strings.Join(missing, ", "))
	}
	slices.SortFunc(rows, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("# Scripts\n\n")
	b.WriteString("Every file in `scripts/`, from its header comment. Glue lives here; commands with state and decisions " +
		"worth tests are `lab`'s ([`lab`](cli/lab.md)), entry points are `just` recipes ([`just`](just.md)).\n\n")
	b.WriteString(table([]string{"Script", "What it does", "Usage"}, rows))
	return []Page{{Path: Dir + "/scripts.md", Content: []byte(b.String())}}, nil
}

// scriptHeader is the comment block after the shebang (blank lines before it skipped), its # markers removed, or a
// Python module docstring; "" when code comes first
func scriptHeader(body string) string {
	lines := strings.Split(body, "\n")
	if len(lines) > 0 && strings.HasPrefix(lines[0], "#!") {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return ""
	}
	if rest, ok := strings.CutPrefix(lines[0], `"""`); ok {
		doc := strings.Join(append([]string{rest}, lines[1:]...), "\n")
		if end := strings.Index(doc, `"""`); end >= 0 {
			return doc[:end]
		}
		return ""
	}
	var block []string
	for _, line := range lines {
		text, ok := strings.CutPrefix(strings.TrimSpace(line), "#")
		if !ok {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(text), "shellcheck ") {
			continue
		}
		block = append(block, strings.TrimSpace(text))
	}
	return strings.Join(block, "\n")
}

// firstSentence is the header's first paragraph up to its first ". " (the period kept), lines joined
func firstSentence(header string) string {
	paragraph, _, _ := strings.Cut(strings.TrimSpace(header), "\n\n")
	var kept []string
	for _, line := range strings.Split(paragraph, "\n") {
		if strings.HasPrefix(line, "Usage:") {
			break
		}
		kept = append(kept, line)
	}
	text := strings.Join(strings.Fields(strings.Join(kept, " ")), " ")
	if i := strings.Index(text, ". "); i >= 0 {
		return text[:i+1]
	}
	return text
}

// escapeAngles keeps <arg> and & literal in a Markdown table, apostrophes and quotes left as they are
var escapeAngles = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
