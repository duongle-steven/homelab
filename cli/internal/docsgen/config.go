package docsgen

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Schema is config.json's JSON schema, relative to the repository's root
const Schema = "infra/config.schema.json"

// Config is docs/reference/generated/config.md, from infra/config.schema.json: one row per field, in its order
func Config(root string) ([]Page, error) {
	raw, err := os.ReadFile(filepath.Join(root, Schema))
	if err != nil {
		return nil, err
	}
	// A yaml.Node keeps the properties' order (JSON is YAML), which a map would lose
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", Schema, err)
	}
	if len(doc.Content) != 1 {
		return nil, fmt.Errorf("%s: not one document", Schema)
	}
	var rows [][]string
	var walk func(prefix string, schema *yaml.Node)
	walk = func(prefix string, schema *yaml.Node) {
		required := stringsOf(field(schema, "required"))
		props := field(schema, "properties")
		if props == nil {
			return
		}
		for i := 0; i+1 < len(props.Content); i += 2 {
			name, sub := props.Content[i].Value, props.Content[i+1]
			req := "no"
			if slices.Contains(required, name) {
				req = "yes"
			}
			rows = append(rows, []string{prefix + name, typeOf(sub), req, markup.Replace(scalar(field(sub, "description")))})
			walk(prefix+name+".", sub)
		}
	}
	walk("", doc.Content[0])
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("# `config.json`\n\n")
	b.WriteString("Each environment's settings that depend on where it runs, in `infra/<env>/cluster/config.json`, from " +
		"its schema `" + Schema + "` (`scripts/check-env-config` validates every environment's file against it). " +
		"See [production's configuration](../../how-to/install/production/configuration.md).\n\n")
	b.WriteString(table([]string{"Field", "Type", "Required", "Description"}, rows))
	return []Page{{Path: Dir + "/config.md", Content: []byte(b.String())}}, nil
}

// field is a mapping node's value for key, or nil
func field(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func scalar(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	return n.Value
}

func stringsOf(n *yaml.Node) []string {
	if n == nil {
		return nil
	}
	var out []string
	for _, c := range n.Content {
		out = append(out, c.Value)
	}
	return out
}

// typeOf names a schema's type: "array of string", "map of string" for an object with only additionalProperties
func typeOf(n *yaml.Node) string {
	t := scalar(field(n, "type"))
	switch {
	case t == "array" && field(n, "items") != nil:
		return "array of " + typeOf(field(n, "items"))
	case t == "object" && field(n, "properties") == nil && field(field(n, "additionalProperties"), "type") != nil:
		return "map of " + typeOf(field(n, "additionalProperties"))
	}
	return t
}
