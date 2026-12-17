package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const schemaFixture = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "required": ["domain", "network"],
  "additionalProperties": false,
  "properties": {
    "domain": {"type": "string", "description": "The domain | <app> lives under"},
    "network": {
      "type": "object",
      "required": ["prefix_length"],
      "properties": {
        "gateway": {"type": "string", "description": "The router"},
        "prefix_length": {"type": "integer", "description": "The prefix"},
        "blocked_egress": {"type": "array", "items": {"type": "string"}, "description": "Blocked"}
      }
    }
  }
}`

func TestConfigPage(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "infra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "infra", "config.schema.json"), []byte(schemaFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	pages, err := Config(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Path != "docs/reference/generated/config.md" {
		t.Fatalf("pages: %+v", pages)
	}
	page := string(pages[0].Content)
	for _, want := range []string{
		"| Field | Type | Required | Description |",
		"| domain | string | yes | The domain \\| &lt;app&gt; lives under |",
		"| network | object | yes |",
		"| network.gateway | string | no | The router |",
		"| network.prefix_length | integer | yes | The prefix |",
		"| network.blocked_egress | array of string | no | Blocked |",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	// The schema's order, not sorted
	if strings.Index(page, "| domain |") > strings.Index(page, "| network |") ||
		strings.Index(page, "network.gateway") > strings.Index(page, "network.prefix_length") {
		t.Errorf("not in the schema's order:\n%s", page)
	}
}
