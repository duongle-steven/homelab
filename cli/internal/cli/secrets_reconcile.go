package cli

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/cli/internal/guard"
	"github.com/duongle-steven/homelab/cli/internal/reconcile"
	"github.com/duongle-steven/homelab/cli/internal/release"
	"github.com/duongle-steven/homelab/cli/internal/rotate"
	"github.com/duongle-steven/homelab/cli/internal/secrets"
	"github.com/spf13/cobra"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func newReconcileCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reconcile",
		Short: "Bring a running OpenBao in step with git: its policies and roles, and added destinations of generated secrets",
		Long: "OpenBao reads the policies and roles of platform/openbao/values.yaml only at its first start, and a " +
			"destination added to a generated secret would get a value of its own. This writes the policies and roles " +
			"that differ, showing each line, and copies a generated secret's value to its new destinations, never " +
			"printing one, under that secret's rotation lock. just infra deploy production runs it before Argo CD " +
			"sees the release. The policy and role admin are only reported, what git does not declare is left and " +
			"named, and a cluster without OpenBao yet has nothing to do. Production takes them only from a release " +
			"(HEAD at its tag) or from the commit --commit names, without uncommitted changes.",
		Example: "  lab secrets reconcile --check\n  lab secrets reconcile",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			check, _ := cmd.Flags().GetBool("check")
			e, err := forgejoEnv(cmd)
			if err != nil {
				return err
			}
			commit, _ := cmd.Flags().GetString("commit")
			if e.Name == "production" && !check {
				if err := writesFrom(e.Root, commit); err != nil {
					return err
				}
			}
			config, err := reconcile.LoadConfig(e.Root)
			if err != nil {
				return err
			}
			generated, err := reconcile.LoadGenerated(e.Root, e.Name)
			if err != nil {
				return err
			}
			rest, err := clientcmd.BuildConfigFromFlags("", e.Kubeconfig)
			if err != nil {
				return fmt.Errorf("kubeconfig %s: %w", e.Kubeconfig, err)
			}
			kube, err := kubernetes.NewForConfig(rest)
			if err != nil {
				return err
			}
			installed, err := openBaoInstalled(ctx, kube, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if !installed {
				fmt.Fprintln(out, "OpenBao is not installed yet: it configures itself at its first start")
				return nil
			}
			var store *secrets.Store
			// A first install's OpenBao may still wait for its volume, as sync, next in the deploy, allows for
			if err := retryFor(ctx, 30*time.Minute, 15*time.Second, cmd.ErrOrStderr(), func() error {
				store, err = secrets.Open(ctx, rest)
				return err
			}); err != nil {
				return err
			}
			defer func() {
				if err := store.Close(context.WithoutCancel(ctx)); err != nil {
					fmt.Fprintln(cmd.ErrOrStderr(), "warning:", err)
				}
			}()
			locker := &rotate.LeaseLocker{Kube: kube, Namespace: "secrets-rotation", Env: e.Name, Out: cmd.ErrOrStderr()}
			found, err := reconcile.Run(ctx, store, config, generated, reconcile.Options{Check: check, Out: out,
				Lock: func(ctx context.Context, name string) (context.Context, func(), error) {
					// Without the rotation's namespace nothing rotates: a cluster still growing, a sandbox without its group
					if _, err := kube.CoreV1().Namespaces().Get(ctx, locker.Namespace, metav1.GetOptions{}); apierrors.IsNotFound(err) {
						return ctx, func() {}, nil
					}
					return locker.Lock(ctx, rotate.Entry{Name: name}, who(), 5*time.Minute)
				}})
			switch {
			case err != nil:
				return err
			case check && found.Differs > 0:
				return fmt.Errorf("%d differences between OpenBao and git that lab secrets reconcile --env %s writes, %d left to a person", found.Differs, e.Name, found.ByHand)
			case check && found.ByHand > 0:
				return fmt.Errorf("%d differences between OpenBao and git left to a person", found.ByHand)
			case found.ByHand > 0:
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d differences between OpenBao and git are left to a person, named above\n", found.ByHand)
			case found.Differs == 0:
				fmt.Fprintln(out, "OpenBao is in step with git")
			}
			return nil
		},
	}
	cmd.Flags().String("env", "production", "production, or sandbox")
	cmd.Flags().Bool("check", false, "only report, and fail when something differs")
	cmd.Flags().String("commit", "", "production: write from this commit, which HEAD must be (just infra deploy passes the one it verified); without it, HEAD must be at a release's tag")
	return cmd
}

// writesFrom refuses to write production's OpenBao from a tree nobody released: a feature branch, or a checkout that
// moved while the deploy was applying
func writesFrom(root, commit string) error {
	head, err := guard.Clean(root)
	if err != nil {
		return err
	}
	if commit != "" {
		return sameCommit(head, commit)
	}
	out, err := exec.Command("git", "-C", root, "tag", "--points-at", head, "--list", "v*").Output()
	if err != nil {
		return fmt.Errorf("git tag: %w", err)
	}
	for tag := range strings.FieldsSeq(string(out)) {
		if v, err := release.Parse(tag); err == nil && v.RC == 0 {
			return nil
		}
	}
	return fmt.Errorf("HEAD %.12s is no release: check out the tag production runs, or name the commit with --commit", head)
}

// openBaoInstalled tells a cluster still being built from one whose OpenBao does not answer, which must fail. The API
// server of a node that just restarted is asked again for a while.
func openBaoInstalled(ctx context.Context, kube kubernetes.Interface, log io.Writer) (bool, error) {
	installed := false
	err := retryFor(ctx, 2*time.Minute, 10*time.Second, log, func() error {
		_, err := kube.AppsV1().StatefulSets("openbao").Get(ctx, "openbao", metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return nil
		}
		installed = err == nil
		return err
	})
	return installed, err
}
