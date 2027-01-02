package docsgen

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// entry is one value a values file sets
type entry struct {
	// Path is the full dotted path (app-template.blocky.cacheItems); a key holding a dot is quoted (a."b.c")
	Path string
	// Node is the value, its alias resolved
	Node *yaml.Node
	// Line is the key's line in the file, from 1
	Line int
	// Reason is the comment covering the value, on one line: its own, or else the nearest block's that covers it
	Reason string
}

// coveredMax is how many values a block's comment explains: one on resources covers the requests and limits, one on a
// block of forty explains the block, not each choice in it
const coveredMax = 6

// notReason is a comment that explains nothing: a tool's directive or a bare TODO
var notReason = regexp.MustCompile(`^(yamllint |renovate: |TODO$)`)

// readValues reads a values file's values in its order. A list, a text and each resource of rawResources is one value.
// An app file's homelab: is its description (lab catalog generate), not a value
func readValues(path string) ([]entry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil
	}
	lines := strings.Split(string(raw), "\n")
	var out []entry
	var walk func(prefix string, n *yaml.Node, covering string)
	walk = func(prefix string, n *yaml.Node, covering string) {
		for _, p := range pairsOf(n) {
			key, value := p[0], resolved(p[1])
			if prefix == "" && key.Value == "homelab" && value.Kind == yaml.SequenceNode {
				continue
			}
			path := joinPath(prefix, key.Value)
			reason := strings.TrimSpace(commentAbove(lines, key) + " " + commentBeside(key, p[1]))
			if value.Kind == yaml.MappingNode && len(pairsOf(value)) > 0 && lastKey(prefix) != "rawResources" {
				if reason == "" || countValues(value) > coveredMax {
					reason = covering
				}
				walk(path, value, reason)
				continue
			}
			if reason == "" {
				reason = covering
			}
			out = append(out, entry{Path: path, Node: value, Line: key.Line, Reason: reason})
		}
	}
	walk("", doc.Content[0], "")
	return out, nil
}

// resolved follows an alias to its anchor's node
func resolved(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// pairsOf is a mapping's keys and values, a merge key's (<<) added after its own
func pairsOf(n *yaml.Node) [][2]*yaml.Node {
	var own, merged [][2]*yaml.Node
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != "<<" {
			own = append(own, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
			seen[n.Content[i].Value] = true
		}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != "<<" {
			continue
		}
		from := []*yaml.Node{resolved(n.Content[i+1])}
		if from[0].Kind == yaml.SequenceNode {
			from = from[0].Content
		}
		for _, f := range from {
			for _, p := range pairsOf(resolved(f)) {
				if !seen[p[0].Value] {
					merged, seen[p[0].Value] = append(merged, p), true
				}
			}
		}
	}
	return append(own, merged...)
}

// countValues counts what readValues would return below a mapping
func countValues(n *yaml.Node) int {
	pairs := pairsOf(n)
	if n.Kind != yaml.MappingNode || len(pairs) == 0 {
		return 1
	}
	count := 0
	for _, p := range pairs {
		count += countValues(resolved(p[1]))
	}
	return count
}

func joinPath(prefix, key string) string {
	if strings.Contains(key, ".") {
		key = `"` + key + `"`
	}
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// splitPath is joinPath's inverse
func splitPath(path string) []string {
	var keys []string
	for path != "" {
		if strings.HasPrefix(path, `"`) {
			if end := strings.Index(path[1:], `"`); end >= 0 {
				keys = append(keys, path[1:end+1])
				path = strings.TrimPrefix(path[end+2:], ".")
				continue
			}
		}
		key, rest, _ := strings.Cut(path, ".")
		keys, path = append(keys, key), rest
	}
	return keys
}

func lastKey(path string) string {
	keys := splitPath(path)
	if len(keys) == 0 {
		return ""
	}
	return keys[len(keys)-1]
}

// commentAbove is the comment lines touching the key from above. Read from the source: yaml attaches a file's header,
// and a comment a blank line away, to the next key as well
func commentAbove(lines []string, key *yaml.Node) string {
	if key.Line < 1 || key.Line > len(lines) || strings.TrimSpace(lines[key.Line-1][:min(key.Column-1, len(lines[key.Line-1]))]) != "" {
		return "" // not the first on its line: a flow map's key
	}
	var text []string
	for i := key.Line - 2; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		// At another indent it belongs to something else: the end of a text above, or the block before
		if !strings.HasPrefix(l, "#") || strings.Index(lines[i], "#") != key.Column-1 {
			break
		}
		if l = clean(l); l != "" {
			text = append([]string{l}, text...)
		}
	}
	return strings.Join(text, " ")
}

func commentBeside(key, value *yaml.Node) string {
	for _, c := range []string{key.LineComment, value.LineComment} {
		if c = clean(c); c != "" {
			return c
		}
	}
	return ""
}

func clean(comment string) string {
	c := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(comment), "#"))
	if notReason.MatchString(c) {
		return ""
	}
	return c
}
