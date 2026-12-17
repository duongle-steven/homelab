package docsgen

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
)

// markup escapes what Markdown would take for HTML (a doc names <env>), keeping apostrophes readable
var markup = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// justDump is `just --dump --dump-format json` in root (replaced in tests)
var justDump = func(root string) ([]byte, error) {
	cmd := exec.Command("just", "--dump", "--dump-format", "json")
	cmd.Dir = root
	return cmd.Output()
}

type justParameter struct {
	Name    string  `json:"name"`
	Long    *string `json:"long"`
	Default *string `json:"default"`
}

type justRecipe struct {
	Doc        *string         `json:"doc"`
	Private    bool            `json:"private"`
	Parameters []justParameter `json:"parameters"`
}

type justModule struct {
	Recipes map[string]justRecipe `json:"recipes"`
	Modules map[string]justModule `json:"modules"`
}

// Just is docs/reference/generated/just.md: every public recipe, one table per module, the root's first
func Just(root string) ([]Page, error) {
	raw, err := justDump(root)
	if err != nil {
		return nil, err
	}
	var top justModule
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("# `just` recipes\n\n")
	b.WriteString("Every public recipe of the `justfile` and its modules (`just --list --list-submodules`). " +
		"Options are written `--name`, with their default after `=`.\n\n")
	var module func(prefix, title string, m justModule)
	module = func(prefix, title string, m justModule) {
		names := make([]string, 0, len(m.Recipes))
		for n, r := range m.Recipes {
			if !r.Private && !strings.HasPrefix(n, "_") {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		if len(names) > 0 {
			var rows [][]string
			for _, n := range names {
				rows = append(rows, justRow(prefix+n, m.Recipes[n]))
			}
			b.WriteString("## " + title + "\n\n")
			b.WriteString(table([]string{"Recipe", "Options", "What it does"}, rows))
			b.WriteString("\n")
		}
		subs := make([]string, 0, len(m.Modules))
		for n := range m.Modules {
			subs = append(subs, n)
		}
		slices.Sort(subs)
		for _, n := range subs {
			module(prefix+n+"::", "`"+prefix+n+"`", m.Modules[n])
		}
	}
	module("", "`just`", top)
	return []Page{{Path: Dir + "/just.md", Content: []byte(b.String())}}, nil
}

// justRow is one recipe's row: its name, its options and its doc attribute (HTML-escaped: docs name <env>)
func justRow(name string, r justRecipe) []string {
	var opts []string
	for _, p := range r.Parameters {
		o := p.Name
		if p.Long != nil {
			o = "--" + *p.Long
		}
		if p.Default != nil && *p.Default != "" {
			o += "=" + *p.Default
		}
		opts = append(opts, o)
	}
	option, doc := "—", "—"
	if len(opts) > 0 {
		option = strings.Join(opts, " ")
	}
	if r.Doc != nil && *r.Doc != "" {
		doc = markup.Replace(*r.Doc)
	}
	return []string{"just " + name, option, doc}
}
