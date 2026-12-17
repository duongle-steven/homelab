package docsgen

import (
	"strings"
	"testing"
)

const justFixture = `{
  "recipes": {
    "dev": {"name": "dev", "doc": "The sandbox's tests", "private": false,
      "parameters": [{"name": "base", "long": "base", "default": "origin/master"}, {"name": "full", "long": "full", "default": ""}]},
    "_helper": {"name": "_helper", "doc": null, "private": false, "parameters": []},
    "hidden": {"name": "hidden", "doc": "no", "private": true, "parameters": []},
    "plain": {"name": "plain", "doc": null, "private": false, "parameters": [{"name": "env", "long": null, "default": null}]}
  },
  "modules": {
    "infra": {"recipes": {"deploy": {"name": "deploy", "doc": "Apply infra/<env>", "private": false, "parameters": []}}, "modules": {}}
  }
}`

func TestJustPage(t *testing.T) {
	saved := justDump
	t.Cleanup(func() { justDump = saved })
	justDump = func(string) ([]byte, error) { return []byte(justFixture), nil }
	pages, err := Just("")
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Path != "docs/reference/generated/just.md" {
		t.Fatalf("pages: %+v", pages)
	}
	page := string(pages[0].Content)
	for _, want := range []string{"| just dev |", "--base=origin/master", "--full", "| just infra::deploy |", "Apply infra/&lt;env&gt;", "| just plain | env | — |"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	for _, not := range []string{"_helper", "hidden"} {
		if strings.Contains(page, not) {
			t.Errorf("page has %q", not)
		}
	}
	if strings.Index(page, "just dev") > strings.Index(page, "just infra::deploy") {
		t.Errorf("the root's recipes come first")
	}
}
