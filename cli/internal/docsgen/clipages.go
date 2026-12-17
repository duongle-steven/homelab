package docsgen

import (
	"bytes"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
)

// CLIPages writes one page per lab command under docs/reference/generated/cli/ with cobra's own generator; the entry
// is lab.md
func CLIPages(root *cobra.Command) Generator {
	return func(string) ([]Page, error) {
		var pages []Page
		var walk func(c *cobra.Command) error
		walk = func(c *cobra.Command) error {
			c.DisableAutoGenTag = true
			var b bytes.Buffer
			b.WriteString(Header)
			if err := doc.GenMarkdownCustom(c, &b, func(s string) string { return s }); err != nil {
				return err
			}
			name := strings.ReplaceAll(c.CommandPath(), " ", "_") + ".md"
			pages = append(pages, Page{Path: Dir + "/cli/" + name, Content: b.Bytes()})
			for _, sub := range c.Commands() {
				if !sub.IsAvailableCommand() || sub.IsAdditionalHelpTopicCommand() {
					continue
				}
				if err := walk(sub); err != nil {
					return err
				}
			}
			return nil
		}
		if err := walk(root); err != nil {
			return nil, err
		}
		return pages, nil
	}
}
