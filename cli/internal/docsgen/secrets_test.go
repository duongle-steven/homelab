package docsgen

import (
	"strings"
	"testing"
)

func TestSecretsPage(t *testing.T) {
	pages, err := Secrets("")
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Path != "docs/reference/generated/secrets.md" {
		t.Fatalf("pages: %+v", pages)
	}
	page := string(pages[0].Content)
	if !strings.HasPrefix(page, Header) {
		t.Fatalf("no header")
	}
	for _, want := range []string{
		"| Name | Kind | Class | Period | Environments | OpenBao paths | Readers | Rotated from | Reason |",
		"| forgejo.admin |",
		"by command",
		"every one",
		"CronJob",
		"workstation",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// Rows sorted by name
	var names []string
	for _, line := range strings.Split(page, "\n") {
		if strings.HasPrefix(line, "| ") && !strings.HasPrefix(line, "| Name") {
			names = append(names, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] > names[i] {
			t.Fatalf("not sorted: %s before %s", names[i-1], names[i])
		}
	}
}
