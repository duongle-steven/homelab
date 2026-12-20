package cli

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/duongle-steven/homelab/cli/internal/guard"
	"github.com/spf13/cobra"
)

func newRenovateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "renovate", Short: "Renovate's workflow on GitHub Actions"}
	cmd.AddCommand(newRenovateWatchCmd())
	return cmd
}

// newRenovateWatchCmd fails when Renovate's workflow stopped: GitHub disables a fork's or an idle repository's
// scheduled workflows silently, so platform/renovate's CronJob runs this and RenovateStale reads its last success
// (docs/how-to/operate/renovate.md). The repository is public: no token.
func newRenovateWatchCmd() *cobra.Command {
	var repository, workflow, job string
	var maxAge time.Duration
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Fail unless the workflow is active and its job succeeded on a schedule within --max-age",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			base := os.Getenv("GITHUB_API_URL")
			if base == "" {
				base = "https://api.github.com"
			}
			gh := guard.GitHub{BaseURL: base, HTTP: &http.Client{Timeout: 30 * time.Second}}
			state, err := gh.WorkflowState(cmd.Context(), repository, workflow)
			if err != nil {
				return err
			}
			// Scheduled runs only, and Renovate's own job: a run by hand, or one whose Renovate job was skipped or failed,
			// proves nothing about the schedule (the final review). Five runs span more than --max-age at three a night
			started, found, err := gh.LastJobSuccess(cmd.Context(), repository, workflow, "schedule", job, 5)
			if err != nil {
				return err
			}
			last := "never"
			if found {
				last = started.UTC().Format(time.RFC3339)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "workflow %s: %s, last success %s\n", workflow, state, last)
			switch {
			case state != "active":
				return fmt.Errorf("workflow %s is %s: enable it in the repository's Actions tab", workflow, state)
			case !found:
				return fmt.Errorf("workflow %s has never succeeded", workflow)
			case time.Since(started) > maxAge:
				return fmt.Errorf("workflow %s last succeeded %s ago, older than %s", workflow, time.Since(started).Round(time.Minute), maxAge)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&repository, "repository", "", "owner/name on GitHub")
	cmd.Flags().StringVar(&workflow, "workflow", "renovate.yaml", "the workflow's file name")
	cmd.Flags().StringVar(&job, "job", "renovate", "the job whose success counts (not the gate's)")
	cmd.Flags().DurationVar(&maxAge, "max-age", 26*time.Hour, "the oldest last success that passes")
	_ = cmd.MarkFlagRequired("repository")
	return cmd
}
