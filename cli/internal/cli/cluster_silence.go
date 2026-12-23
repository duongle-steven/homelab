package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/duongle-steven/homelab/cli/internal/portforward"
	"github.com/duongle-steven/homelab/cli/internal/silence"
	"github.com/spf13/cobra"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func newClusterSilenceCmd() *cobra.Command {
	group := &cobra.Command{
		Use:   "silence",
		Short: "Silence the alerts an upgrade causes while it runs",
		Long:  "Silence in Alertmanager the alerts that draining and rebooting the nodes one by one causes with nothing wrong (Ceph's mon and OSD down, Alertmanager's failed notifications, etcd's leader changes). Every other alert still rings. just infra deploy production starts and ends it.",
	}
	group.PersistentFlags().String("env", "", "Environment: production or sandbox (required)")
	if err := group.MarkPersistentFlagRequired("env"); err != nil {
		panic(err)
	}
	group.AddCommand(&cobra.Command{
		Use:     "start",
		Short:   "Silence them, for an hour at most",
		Example: "  lab cluster silence start --env production",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withAlertmanager(cmd, func(ctx context.Context, c silence.Client) error { return c.Start(ctx, cmd.OutOrStdout()) })
		},
	})
	var now bool
	end := &cobra.Command{
		Use:     "end",
		Short:   "End the silences once the cluster has settled, or at once",
		Long:    "Keep the silences only as long as the alerts take to resolve after an upgrade (15 minutes; EtcdLeaderChanges, which counts the last hour, 65), then Alertmanager sends what still fires. With --now they end at once: the upgrade failed.",
		Example: "  lab cluster silence end --env production\n  lab cluster silence end --env production --now",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withAlertmanager(cmd, func(ctx context.Context, c silence.Client) error { return c.End(ctx, now, cmd.OutOrStdout()) })
		},
	}
	end.Flags().BoolVar(&now, "now", false, "End them at once")
	group.AddCommand(end)
	return group
}

// withAlertmanager runs do against a running Alertmanager replica. A node just rebooted can still hold a pod the API
// server reports as running: three tries
func withAlertmanager(cmd *cobra.Command, do func(context.Context, silence.Client) error) error {
	e, err := forgejoEnv(cmd)
	if err != nil {
		return err
	}
	config, err := clientcmd.BuildConfigFromFlags("", e.Kubeconfig)
	if err != nil {
		return fmt.Errorf("kubeconfig %s: %w", e.Kubeconfig, err)
	}
	kube, err := kubernetes.NewForConfig(config)
	if err != nil {
		return err
	}
	for try := 1; ; try++ {
		err = func() error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 20*time.Second)
			defer cancel()
			url, stop, err := portforward.To(ctx, config, kube, "monitoring-system", "monitoring-system-kube-pro-alertmanager", 9093)
			if err != nil {
				return err
			}
			defer stop()
			return do(ctx, silence.Client{URL: url, Now: time.Now})
		}()
		if err == nil || try == 3 || cmd.Context().Err() != nil {
			return err
		}
		select {
		case <-cmd.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}
}
