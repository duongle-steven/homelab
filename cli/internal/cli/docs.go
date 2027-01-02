package cli

import (
	"errors"
	"fmt"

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
			docsgen.Generators["cli"] = docsgen.CLIPages(newRootCmd())
			return f(root)
		}
	}
	var only []string
	generate := &cobra.Command{
		Use:   "generate",
		Short: "Write docs/reference/generated/ and remove what no generator writes",
		Args:  cobra.NoArgs,
		RunE:  run(func(root string) error { return docsgen.Generate(root, only...) }),
	}
	generate.Flags().StringSliceVar(&only, "only", nil, "only these pages (alerts,values), the others left as they are")
	group.AddCommand(generate, &cobra.Command{
		Use:   "check",
		Short: "Fail when a page in docs/reference/generated/ differs from what generate writes, or a value has no reason",
		Args:  cobra.NoArgs,
		RunE: run(func(root string) error {
			// Both, so one run names everything to fix
			return errors.Join(docsgen.CheckReasons(root), docsgen.Check(root))
		}),
	}, &cobra.Command{
		Use:   "missing",
		Short: "Print the values that need a reason and have none, as cli/internal/docsgen/values_missing.txt lists them",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			list, err := docsgen.Missing(root)
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(cmd.OutOrStdout(), list)
			return err
		},
	})
	return group
}
