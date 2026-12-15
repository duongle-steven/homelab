package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/duongle-steven/homelab/cli/internal/scope"
)

func newTestCmd() *cobra.Command {
	test := &cobra.Command{Use: "test", Short: "Choose and check the sandbox tests"}
	test.AddCommand(newTestScopeCmd(), newTestChartsCmd())
	return test
}

func newTestScopeCmd() *cobra.Command {
	var base, tests, config string
	var add []string
	var alone, each, full, check, groups, memory bool
	cmd := &cobra.Command{
		Use:   "scope",
		Short: "Print the Ginkgo label filter of the sandbox specs a change can affect",
		Long: "Reads test/scopes.yaml, the specs' labels in test/e2e and the files changed since --base, and prints one " +
			"line: the label filter of the main run, or with --alone the labels of the specs that run alone after it " +
			"(ORed); nothing when every change is skipped or the main run would select no sandbox spec. --alone --each " +
			"prints one alone label per line, each its own run. --check verifies that the map covers every component and " +
			"that its labels and the specs' agree.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			if !filepath.IsAbs(config) {
				config = filepath.Join(root, config)
			}
			c, err := scope.Load(config)
			if err != nil {
				return err
			}
			specs, err := scope.Specs(root)
			if err != nil {
				return err
			}
			if check {
				tracked, err := scope.Tracked(root)
				if err != nil {
					return err
				}
				problems := c.Check(tracked, specs)
				for _, p := range problems {
					fmt.Fprintln(cmd.ErrOrStderr(), p)
				}
				if len(problems) > 0 {
					return fmt.Errorf("test/scopes.yaml: %d problem(s)", len(problems))
				}
				return nil
			}
			var s scope.Selection
			switch {
			case tests != "":
				if err := c.CheckManual(tests, specs); err != nil {
					return err
				}
				s = scope.ManualSelection(tests)
			case full:
				s = scope.Selection{Full: true}
			default:
				files, err := scope.Changed(root, base)
				if err != nil {
					return err
				}
				if s, err = c.Select(files, scope.FileTests(root)); err != nil {
					return err
				}
			}
			main, aloneLabels := c.Filter(s, specs)
			if len(add) > 0 && !groups {
				return fmt.Errorf("--add names groups for --groups")
			}
			if groups {
				for _, name := range add {
					if _, ok := c.DeployGroups[name]; !ok {
						return fmt.Errorf("%s is no group of test/scopes.yaml (deployGroups: %s)", name, strings.Join(c.AllGroups(), " "))
					}
				}
				filter := strings.Trim(strings.Join(nonEmpty(append([]string{main}, aloneLabels...)), " || "), " |")
				var changed []string
				if !s.Full && !s.Manual {
					if changed, err = scope.Changed(root, base); err != nil {
						return err
					}
				}
				names := c.AllGroups()
				if !s.Full {
					names = c.GroupsFor(filter, specs, changed)
				}
				names = c.WithNeeds(append(names, add...))
				for _, name := range names {
					fmt.Fprintln(cmd.OutOrStdout(), name)
				}
				if memory {
					warnMemory(cmd, c, filter, specs, c.WithNeeds(append(c.GroupsFor("", specs, changed), add...)), names)
				}
				return nil
			}
			switch {
			case !alone:
				fmt.Fprintln(cmd.OutOrStdout(), main)
			case each:
				for _, label := range aloneLabels {
					fmt.Fprintln(cmd.OutOrStdout(), label)
				}
			default:
				fmt.Fprintln(cmd.OutOrStdout(), strings.Join(aloneLabels, " || "))
			}
			return nil
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&base, "base", "origin/master", "compare HEAD with this ref (merge base)")
	flags.BoolVar(&alone, "alone", false, "print the labels of the specs that run alone, after the main run")
	flags.BoolVar(&each, "each", false, "with --alone, one label per line, each its own run")
	flags.BoolVar(&full, "full", false, "the whole suite")
	flags.StringVar(&tests, "tests", "", "exactly these specs (a Ginkgo label filter)")
	flags.BoolVar(&groups, "groups", false, "print the deploy groups the selection needs, one per line (--full: every group)")
	flags.StringSliceVar(&add, "add", nil, "with --groups, these groups too (and their needs): just dev --apps")
	flags.BoolVar(&memory, "memory", false, "with --groups, warn on stderr when the groups' memory passes the sandbox's "+
		"budget (test/scopes.yaml memory), proposing runs that fit")
	flags.BoolVar(&check, "check", false, "verify the map instead of printing a selection")
	flags.StringVar(&config, "config", "test/scopes.yaml", "the map, relative to the repository root")
	cmd.MarkFlagsMutuallyExclusive("full", "tests", "check")
	return cmd
}

// warnMemory writes the groups' estimate to stderr and, over the budget, runs of just dev --tests that each fit it.
func warnMemory(cmd *cobra.Command, c scope.Config, filter string, specs []scope.Spec, base, groups []string) {
	budget := c.Budget()
	if budget == 0 {
		return
	}
	w := cmd.ErrOrStderr()
	total := c.Estimate(groups)
	if total <= budget || filter == "" {
		fmt.Fprintf(w, "lab test scope: the core and groups need about %s of the sandbox's %s\n", scope.GiB(total), scope.GiB(budget))
		return
	}
	fmt.Fprintf(w, "lab test scope: WARNING: the core and groups need about %s, over the sandbox's %s (test/scopes.yaml "+
		"memory): the API server may time out. Split the run, e.g.:\n", scope.GiB(total), scope.GiB(budget))
	apps := ""
	if len(base) > 0 {
		apps = " --apps " + strings.Join(base, ",")
	}
	for _, b := range c.Split(filter, specs, base) {
		over := ""
		if b.Bytes > budget {
			over = ", still over: one spec needs it all"
		}
		fmt.Fprintf(w, "  just dev --tests '%s'%s  # %s, about %s%s\n", b.Filter, apps, strings.Join(b.Groups, " "), scope.GiB(b.Bytes), over)
	}
}

// nonEmpty drops the empty filters (a run with nothing to select)
func nonEmpty(filters []string) []string {
	var out []string
	for _, f := range filters {
		if f != "" {
			out = append(out, "("+f+")")
		}
	}
	return out
}

// zeroSHA is what GitHub sends as the previous commit of a push that creates a branch
const zeroSHA = "0000000000000000000000000000000000000000"

func newTestChartsCmd() *cobra.Command {
	var base string
	var all bool
	cmd := &cobra.Command{
		Use:   "charts",
		Short: "Print the charts and app files the basic checks render for the files changed since --base, uncommitted ones included",
		Long: "One target per line for scripts/render-chart: a chart directory or apps/<name>.yaml. A change to what " +
			"every render reads (scripts/render-chart, scripts/env-values, infra/*/cluster/config.json, " +
			"system/argocd/values*.yaml), --all or a --base of forty zeros prints every target.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := scope.Root()
			if err != nil {
				return err
			}
			var files []string
			if base == zeroSHA {
				all = true
			} else if !all {
				if files, err = scope.ChangedWorkingTree(root, base); err != nil {
					return err
				}
			}
			targets, err := scope.Charts(root, files, all)
			if err != nil {
				return err
			}
			for _, t := range targets {
				fmt.Fprintln(cmd.OutOrStdout(), t)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&base, "base", "origin/master", "compare HEAD with this ref (merge base)")
	cmd.Flags().BoolVar(&all, "all", false, "every chart and app file")
	return cmd
}
