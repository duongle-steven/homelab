package cli

import (
	"github.com/spf13/cobra"

	"github.com/duongle-steven/homelab/cli/internal/catalog"
	"github.com/duongle-steven/homelab/cli/internal/scope"
)

func newCatalogCmd() *cobra.Command {
	group := &cobra.Command{
		Use:   "catalog",
		Short: "Generate Backstage's catalog and Glance's bookmarks and monitor from each app's and component's description",
	}
	group.AddCommand(&cobra.Command{
		Use:   "generate",
		Short: "Write catalog/ and the services.yml block of apps/glance.yaml",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			return catalog.Write(root)
		},
	}, &cobra.Command{
		Use:   "check",
		Short: "Fail when catalog/ or Glance's services.yml differ from what generate writes",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			return catalog.Check(root)
		},
	})
	return group
}
