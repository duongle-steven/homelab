package docsgen

import (
	"strings"
	"testing"
)

func TestCheckReasons(t *testing.T) {
	files := map[string]string{
		"system/x/values.yaml":     "a:\n\n  replicas: 2\n  name: n\n  # why\n  size: 1Gi\n",
		"system/x/values-dev.yaml": "a:\n  size: 2Gi\n",
		"apps/y.yaml":              "on: true\n",
	}
	known := "apps/y.yaml on\nsystem/x/values-dev.yaml a.size\nsystem/x/values.yaml a.replicas\n"
	for name, tc := range map[string]struct {
		listed string
		want   []string
	}{
		"all listed":   {known, nil},
		"a comment is": {"# a comment\n\n" + known, nil},
		"a new one": {strings.Replace(known, "system/x/values.yaml a.replicas\n", "", 1),
			[]string{"system/x/values.yaml:3 a.replicas: say why in a comment"}},
		"an overlay's own": {strings.Replace(known, "system/x/values-dev.yaml a.size\n", "", 1),
			[]string{"system/x/values-dev.yaml:2 a.size: say why in a comment"}},
		"explained since": {known + "system/x/values.yaml a.size\n", []string{"delete from " + missingFile + ": system/x/values.yaml a.size"}},
		"a file gone":     {known + "system/z/values.yaml a\n", []string{"delete from " + missingFile + ": system/z/values.yaml a"}},
		"both": {strings.Replace(known, "apps/y.yaml on\n", "apps/y.yaml off\n", 1),
			[]string{"apps/y.yaml:1 on: say why in a comment", "delete from " + missingFile + ": apps/y.yaml off"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, files)
			err := checkReasons(root, []byte(tc.listed))
			if len(tc.want) == 0 {
				if err != nil {
					t.Error(err)
				}
				return
			}
			if err == nil {
				t.Fatal("no error")
			}
			if got := len(strings.Split(err.Error(), "\n")); got != len(tc.want)+1 {
				t.Errorf("%d lines: %v", got, err)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("missing %q in: %v", w, err)
				}
			}
		})
	}
}

func TestMissingIsTheList(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"system/x/values.yaml": "b: 2\na: 1\n", "system/argocd/values-seed.yaml": "a: 1\n"})
	got, err := Missing(root)
	if err != nil || got != "system/x/values.yaml a\nsystem/x/values.yaml b\n" {
		t.Errorf("%q, %v", got, err)
	}
	if err := checkReasons(root, []byte(got)); err != nil {
		t.Error(err)
	}
}
