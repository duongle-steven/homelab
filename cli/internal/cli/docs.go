package cli

import (
	"github.com/spf13/cobra"

	"github.com/duongle-steven/homelab/cli/internal/docsgen"
	"github.com/duongle-steven/homelab/cli/internal/scope"
)

func newDocsCmd() *cobra.Command {
	group := &cobra.Command{
		Use:   "docs",
		Short: "Generate the Reference pages written from the repository (docs/reference/generated/)",
	}
	run := func(f func(root string) error) func(*cobra.Command, []string) error {
		return func(*cobra.Command, []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			// The CLI's own pages need the command tree, which this package builds
			docsgen.Generators = append(docsgen.Generators, docsgen.CLIPages(newRootCmd()))
			return f(root)
		}
	}
	group.AddCommand(&cobra.Command{
		Use:   "generate",
		Short: "Write docs/reference/generated/ and remove what no generator writes",
		Args:  cobra.NoArgs,
		RunE:  run(docsgen.Generate),
	}, &cobra.Command{
		Use:   "check",
		Short: "Fail when a page in docs/reference/generated/ differs from what generate writes",
		Args:  cobra.NoArgs,
		RunE:  run(docsgen.Check),
	})
	return group
}
