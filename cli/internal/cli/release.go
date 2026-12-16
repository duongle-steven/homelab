package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/duongle-steven/homelab/cli/internal/release"
	"github.com/duongle-steven/homelab/cli/internal/scope"
	"github.com/spf13/cobra"
)

func newReleaseCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "release", Short: "Release rules: the next version, its candidate, its notes (docs/how-to/operate/releases.md)"}
	cmd.AddCommand(newReleasePlanCmd(), newReleaseCheckPullCmd(), newReleasePromotableCmd(), newReleaseNotesCmd())
	return cmd
}

type releasePlan struct {
	Version   string `json:"version"`
	Candidate string `json:"candidate"`
	Notes     string `json:"notes"`
}

func newReleasePlanCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Print the next release, its candidate and its notes for HEAD (nothing is tagged)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			plan, err := planRelease(root)
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(plan)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "version:   %s\ncandidate: %s\n\n%s\n", plan.Version, plan.Candidate, plan.Notes)
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, `print {"version","candidate","notes"}`)
	return cmd
}

func planRelease(root string) (releasePlan, error) {
	from, last, err := release.Base(root)
	if err != nil {
		return releasePlan{}, err
	}
	commits, err := release.Commits(root, from, "HEAD")
	if err != nil {
		return releasePlan{}, err
	}
	var version release.Version
	if last == nil {
		// the first release by tag is First whatever the commits say; Next still refuses nothing or a missing Upgrade:
		if _, err := release.Next(release.Version{}, commits); err != nil {
			return releasePlan{}, err
		}
		version = release.First
	} else if version, err = release.Next(*last, commits); err != nil {
		if errors.Is(err, release.ErrNothing) {
			return releasePlan{}, fmt.Errorf("%w (%s is HEAD's last release)", err, last)
		}
		return releasePlan{}, err
	}
	candidate, err := release.Candidate(root, version)
	if err != nil {
		return releasePlan{}, err
	}
	changelog, err := cliff(root, from, version)
	if err != nil {
		return releasePlan{}, err
	}
	notes := upgradeSection(release.UpgradeNotes(commits))
	if changelog != "" {
		notes += "\n\n" + changelog
	}
	return releasePlan{Version: version.String(), Candidate: candidate.String(), Notes: notes}, nil
}

func upgradeSection(notes []string) string {
	if len(notes) == 0 {
		return "## Upgrade notes\n\nNone."
	}
	lines := make([]string, len(notes))
	for i, n := range notes {
		lines[i] = "- " + strings.ReplaceAll(n, "\n", "\n  ")
	}
	return "## Upgrade notes\n\n" + strings.Join(lines, "\n")
}

// cliff renders the changelog of from..HEAD with cliff.toml; "" when git-cliff is not installed (outside the dev shell).
func cliff(root, from string, version release.Version) (string, error) {
	if _, err := exec.LookPath("git-cliff"); err != nil {
		return "", nil
	}
	rng := "HEAD"
	if from != "" {
		rng = from + "..HEAD"
	}
	cmd := exec.Command("git-cliff", "--config", filepath.Join(root, "cliff.toml"), "--repository", root, "--tag", version.String(), "--strip", "all", rng)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("git-cliff: %w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("git-cliff: %w", err)
	}
	return "## Changes\n" + strings.TrimSpace(string(out)), nil
}

func newReleaseCheckPullCmd() *cobra.Command {
	var base, labels string
	cmd := &cobra.Command{
		Use:   "check-pull",
		Short: "Fail when a pull request's commits lack an Upgrade: footer a breaking commit or a major bump needs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			commits, err := release.Commits(root, base, "HEAD")
			if err != nil {
				return err
			}
			problems := release.PullProblems(commits, strings.Split(labels, ","))
			if len(problems) == 0 {
				return nil
			}
			return fmt.Errorf("upgrade notes missing (docs/how-to/operate/releases.md):\n  %s\nadd one with: git commit --allow-empty -m \"chore: upgrade notes\" -m \"Upgrade: <what a running cluster must do, or none>\"", strings.Join(problems, "\n  "))
		},
	}
	cmd.Flags().StringVar(&base, "base", "", "the pull request's base commit")
	cmd.Flags().StringVar(&labels, "labels", "", "the pull request's labels, comma-separated")
	requireFlags(cmd, "base")
	return cmd
}

func newReleasePromotableCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "promotable <candidate-tag>",
		Short: "Print the final a candidate becomes; print nothing when it is superseded or released on another commit",
		Long: "Prints the final when the candidate is the newest of its version and the final does not exist, or exists on " +
			"the candidate's own commit (a promote re-run resumes). Prints nothing and exits 0 when a newer candidate " +
			"supersedes it or the final is elsewhere: not a failure. Any other error exits 1, so promote fails and can be re-run.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			rc, err := release.Parse(args[0])
			if err != nil {
				return err
			}
			if rc.RC == 0 {
				return fmt.Errorf("%s is not a candidate", rc)
			}
			commit := func(tag string) (string, error) {
				out, err := exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}").Output()
				if err != nil {
					return "", fmt.Errorf("no tag %s here (git fetch --tags)", tag)
				}
				return strings.TrimSpace(string(out)), nil
			}
			rcCommit, err := commit(rc.String())
			if err != nil {
				return err
			}
			out, err := exec.Command("git", "-C", root, "tag", "--list", "v*").Output()
			if err != nil {
				return fmt.Errorf("git tag: %w", err)
			}
			err = release.Promotable(strings.Fields(string(out)), rc)
			switch {
			case errors.Is(err, release.ErrReleased):
				final, ferr := commit(rc.Final().String())
				if ferr != nil {
					return ferr
				}
				if final != rcCommit {
					_, err = fmt.Fprintln(cmd.ErrOrStderr(), err)
					return err
				}
			case errors.Is(err, release.ErrSuperseded):
				_, err = fmt.Fprintln(cmd.ErrOrStderr(), err)
				return err
			case err != nil:
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), rc.Final())
			return err
		},
	}
}

func newReleaseNotesCmd() *cobra.Command {
	var from, to string
	cmd := &cobra.Command{
		Use:   "notes",
		Short: "Print the upgrade notes of from..to (from \"\": every commit of to)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			commits, err := release.Commits(root, from, to)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), upgradeSection(release.UpgradeNotes(commits)))
			return err
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "the running release's tag (\"\" when none)")
	cmd.Flags().StringVar(&to, "to", "", "the target release's tag")
	requireFlags(cmd, "to")
	return cmd
}
