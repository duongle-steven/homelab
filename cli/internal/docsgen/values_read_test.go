package docsgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readFixture writes content as a values file and reads it: each entry as "path=reason"
func readFixture(t *testing.T, name, content string) []string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := readValues(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Path+"="+e.Reason)
	}
	return got
}

func TestReadValuesComments(t *testing.T) {
	seven := "k1: 1\n  k2: 2\n  k3: 3\n  k4: 4\n  k5: 5\n  # own\n  k6: 6\n  k7: 7\n"
	for name, tc := range map[string]struct{ in, want string }{
		"above":                      {"# size\ncacheItems: 20000\n", "cacheItems=size"},
		"beside":                     {"cacheItems: 20000  # size\n", "cacheItems=size"},
		"beside a list's key":        {"args:  # why\n  - a\n", "args=why"},
		"two lines":                  {"# two\n# lines\na: 1\n", "a=two lines"},
		"above and beside":           {"# one\na: 1  # two\n", "a=one two"},
		"a small block":              {"# sized\nresources:\n  requests:\n    cpu: 1\n    memory: 2\n  limits:\n    memory: 3\n", "resources.requests.cpu=sized|resources.requests.memory=sized|resources.limits.memory=sized"},
		"a large block":              {"# all\nb:\n  " + seven, "b.k1=|b.k2=|b.k3=|b.k4=|b.k5=|b.k6=own|b.k7="},
		"the value's own wins":       {"# block\nb:\n  # own\n  x: 1\n  y: 2\n", "b.x=own|b.y=block"},
		"the nearer block wins":      {"# far\na:\n  # near\n  b:\n    c: 1\n", "a.b.c=near"},
		"a file's header":            {"# file header\n\na: 1\n", "a="},
		"a blank line between":       {"b: 1\n\n# about c\nc: 2\n", "b=|c=about c"},
		"a comment under the last":   {"a:\n  b: 1\n  # left over\n\nc: 2\n", "a.b=|c="},
		"after a multi-line text":    {"a: |\n  # in the text\nb: 1\n", "a=|b="},
		"a flow map":                 {"# both\nlimits: {cpu: 1, memory: 2}\n", "limits.cpu=both|limits.memory=both"},
		"a hash in a string":         {"a: \"x # y\"\n", "a="},
		"a tool's directive, a TODO": {"# yamllint disable-line\na: 1\nb: 2  # TODO\n", "a=|b="},
	} {
		t.Run(name, func(t *testing.T) {
			if got := strings.Join(readFixture(t, "values.yaml", tc.in), "|"); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestReadValuesShape(t *testing.T) {
	for name, tc := range map[string]struct{ file, in, want string }{
		"lists and empty maps are one value": {"values.yaml", "a: [1, 2]\nb:\n  - c: 1\n    d: 2\ne: {}\nf:\n", "a=|b=|e=|f="},
		"an anchor's copy is read":           {"values.yaml", "x: &p\n  cpu: 1\ny: *p\n", "x.cpu=|y.cpu="},
		"a merge key adds its map's":         {"values.yaml", "x: &p\n  cpu: 1\n  memory: 2\ny:\n  <<: *p\n  cpu: 3\n", "x.cpu=|x.memory=|y.cpu=|y.memory="},
		"a resource is one value":            {"values.yaml", "rawResources:\n  a:\n    kind: X\n    spec: {b: 1}\n  # why\n  c:\n    kind: Y\n", "rawResources.a=|rawResources.c=why"},
		"a dotted key is quoted":             {"values.yaml", "a:\n  b.c: 1\n", `a."b.c"=`},
		"an app's description is no value":   {"app.yaml", "homelab:\n  - name: X\na: 1\n", "a="},
		"an empty file":                      {"values.yaml", "# nothing\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := strings.Join(readFixture(t, tc.file, tc.in), "|"); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestReadValuesNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "values.yaml")
	if err := os.WriteFile(path, []byte("\na:\n  b: 1\n  c: [x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readValues(path); err == nil || !strings.Contains(err.Error(), "values.yaml") {
		t.Errorf("a broken file's error names it: %v", err)
	}
	if err := os.WriteFile(path, []byte("\na:\n  b: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readValues(path)
	if err != nil || len(got) != 1 || got[0].Line != 3 || got[0].Node.Value != "1" {
		t.Errorf("the value and its line: %+v, %v", got, err)
	}
}

// readOne is the only value of a values file holding content
func readOne(t *testing.T, content string) entry {
	t.Helper()
	path := filepath.Join(t.TempDir(), "values.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readValues(path)
	if err != nil || len(got) != 1 {
		t.Fatalf("%q: one value wanted: %+v, %v", content, got, err)
	}
	return got[0]
}
