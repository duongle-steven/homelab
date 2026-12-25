package cluster

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// upgrader is what Upgrade does to one node; the commands behind it (nix, nixos-rebuild, ssh, kubectl) run from the
// workstation like nixie and enroll do
type upgrader interface {
	// isCurrent reports whether the node runs the system its flake builds now
	isCurrent(context.Context, host) (bool, error)
	// enrolled reports whether a joiner holds the token enroll writes: without it its k3s never started
	enrolled(context.Context, host) (bool, error)
	// backend is flannel's backend the node runs and the one its flake builds
	backend(context.Context, host) (running, wanted string, err error)
	drain(context.Context, host) error
	// rebuild switches the node to its flake's system, rebooting it when the kernel or initrd changed
	rebuild(context.Context, host) error
	ready(context.Context, host) error
	// healthy: every node Ready and, once a CephCluster exists, every mon and OSD running and Ceph HEALTH_OK
	healthy(context.Context) error
	// settled: healthy, and every node's load at most twice its CPUs, both held for settleFor without a break
	settled(context.Context) error
	uncordon(context.Context, host) error
}

// settleFor is how long the cluster must stay healthy and unloaded before each drain: nodes just woken or rebooted (the
// testbed's stopped VMs, k3s activating at a load of 10 to 19) are Ready and healthy long before they can take a drain
// (the LAN DNS step's testbed runs failed three times on the first, NixOS 26.11's twice on the one after a reboot)
const settleFor = 3 * time.Minute

// Upgrade rebuilds the installed nodes in place from the node flake at flakeDir, one at a time (the initializer
// first): a node already on its system is skipped; for the others the cluster must have settled first (a
// degraded cluster is never made worse, and one still busy from the last reboot is left alone), then the node is drained,
// rebuilt, waited for and uncordoned, and the cluster must be healthy again before the next (a node's Ceph mon and OSD
// run only on it, so they come back only once it is uncordoned). It stops at the first failure; a failed drain
// uncordons the node again, and a node that fails later, before its uncordon, stays cordoned.
func Upgrade(ctx context.Context, environment, flakeDir string, progress io.Writer) error {
	cfg, err := loadConfig(environment)
	if err != nil {
		return err
	}
	flake, err := filepath.Abs(flakeDir)
	if err != nil {
		return err
	}
	kubeconfig, err := filepath.Abs(filepath.Join("infra", environment, "kubeconfig.yaml"))
	if err != nil {
		return err
	}
	return upgrade(ctx, cfg, commands{flake: flake, kubeconfig: kubeconfig, progress: progress}, progress)
}

func upgrade(ctx context.Context, cfg config, nodes upgrader, progress io.Writer) error {
	for i, node := range append([]host{cfg.seed}, cfg.joiners...) {
		current, err := nodes.isCurrent(ctx, node)
		if err != nil {
			return fmt.Errorf("%s: %w", node.name, err)
		}
		if current {
			_, _ = fmt.Fprintf(progress, "%s: up to date\n", node.name)
			continue
		}
		// A joiner nixie installed but enroll never reached is no node of the cluster yet: nothing to drain or wait
		// for, and enroll joins it after this with the new system (gating on it would stop that enroll for good)
		if i > 0 {
			enrolled, err := nodes.enrolled(ctx, node)
			if err != nil {
				return fmt.Errorf("%s: %w", node.name, err)
			}
			if !enrolled {
				_, _ = fmt.Fprintf(progress, "%s: not enrolled yet: rebuilding without draining\n", node.name)
				if err := nodes.rebuild(ctx, node); err != nil {
					return fmt.Errorf("%s: rebuild: %w (fix it, then run the upgrade again)", node.name, err)
				}
				continue
			}
		}
		// k3s changes flannel's backend only with every node at once: rolled node by node, the nodes on each side
		// cannot reach the others' pods (G12, docs/superpowers/specs/2026-11-26-lan-encryption-design.md)
		running, wanted, err := nodes.backend(ctx, node)
		if err != nil {
			return fmt.Errorf("%s: flannel backend: %w", node.name, err)
		}
		if running != wanted {
			return fmt.Errorf("%s: flannel backend changes from %s to %s: k3s needs every node switched at once; reinstall the cluster (docs/how-to/install/production/deployment.md)", node.name, running, wanted)
		}
		_, _ = fmt.Fprintf(progress, "%s: upgrading\n", node.name)
		for _, step := range []struct {
			name string
			run  func() error
		}{
			{"wait for a settled cluster before draining", func() error { return nodes.settled(ctx) }},
			{"drain", func() error {
				err := nodes.drain(ctx, node)
				if err == nil {
					return nil
				}
				// Left cordoned, its pinned Ceph mon cannot schedule and the next run's health gate refuses for good
				if uerr := nodes.uncordon(ctx, node); uerr != nil {
					return fmt.Errorf("%w; uncordoning it failed too: %v (kubectl uncordon %s)", err, uerr, node.name)
				}
				return fmt.Errorf("%w (uncordoned it again)", err)
			}},
			{"rebuild", func() error { return nodes.rebuild(ctx, node) }},
			{"wait for Ready", func() error { return nodes.ready(ctx, node) }},
			{"uncordon", func() error { return nodes.uncordon(ctx, node) }},
			{"wait for a healthy cluster", func() error { return nodes.healthy(ctx) }},
		} {
			if err := step.run(); err != nil {
				return fmt.Errorf("%s: %s: %w (fix it, then run the upgrade again)", node.name, step.name, err)
			}
		}
		_, _ = fmt.Fprintf(progress, "%s: upgraded\n", node.name)
	}
	return nil
}

type commands struct {
	flake, kubeconfig string
	progress          io.Writer
}

func (c commands) output(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// run shows the command's output: a rebuild takes minutes
func (c commands) run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = c.progress, c.progress
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (c commands) ssh(ctx context.Context, node host, command string) (string, error) {
	return c.output(ctx, "ssh", "-o", "BatchMode=yes", "root@"+node.address.Addr().String(), command)
}

func (c commands) kubectl(ctx context.Context, args ...string) (string, error) {
	return c.output(ctx, "kubectl", append([]string{"--kubeconfig", c.kubeconfig}, args...)...)
}

func (c commands) target(node host) string {
	return "path:" + c.flake + "#nixosConfigurations." + node.name + ".config.system.build.toplevel"
}

func (c commands) isCurrent(ctx context.Context, node host) (bool, error) {
	want, err := c.output(ctx, "nix", "build", "--no-link", "--print-out-paths", "--no-write-lock-file", c.target(node))
	if err != nil {
		return false, err
	}
	running, err := c.ssh(ctx, node, "readlink -f /run/current-system")
	if err != nil {
		return false, err
	}
	return running == want, nil
}

func (c commands) enrolled(ctx context.Context, node host) (bool, error) {
	out, err := c.ssh(ctx, node, "test -f "+tokenPath+" && echo yes || echo no")
	if err != nil {
		return false, err
	}
	return out == "yes", nil
}

func (c commands) backend(ctx context.Context, node host) (string, string, error) {
	running, err := c.ssh(ctx, node, "if ip link show flannel-wg >/dev/null 2>&1; then echo wireguard-native; "+
		"elif ip link show flannel.1 >/dev/null 2>&1; then echo vxlan; else echo none; fi")
	if err != nil {
		return "", "", err
	}
	if running == "none" {
		return "", "", fmt.Errorf("neither flannel-wg nor flannel.1 on the node: is k3s running?")
	}
	wanted, err := c.output(ctx, "nix", "eval", "--raw", "--no-write-lock-file",
		"path:"+c.flake+"#nixosConfigurations."+node.name+".config.services.k3s.extraFlags",
		"--apply", `flags: let b = builtins.filter (f: builtins.match "--flannel-backend=.*" f != null) flags; in `+
			`if b == [] then "vxlan" else builtins.substring 18 100 (builtins.head b)`)
	if err != nil {
		return "", "", err
	}
	return running, wanted, nil
}

func (c commands) drain(ctx context.Context, node host) error {
	_, err := c.kubectl(ctx, "drain", node.name, "--ignore-daemonsets", "--delete-emptydir-data", "--timeout=10m")
	return err
}

func (c commands) rebuild(ctx context.Context, node host) error {
	if err := c.run(ctx, "nixos-rebuild", "switch", "--flake", "path:"+c.flake+"#"+node.name,
		"--target-host", "root@"+node.address.Addr().String()); err != nil {
		return err
	}
	// A new kernel, initrd or kernel modules only take effect after a reboot
	changed, err := c.ssh(ctx, node, `for f in initrd kernel kernel-modules; do `+
		`[ "$(readlink -f /run/booted-system/$f)" = "$(readlink -f /run/current-system/$f)" ] || echo $f; done`)
	if err != nil {
		return err
	}
	if changed == "" {
		return nil
	}
	_, _ = fmt.Fprintf(c.progress, "%s: rebooting (%s changed)\n", node.name, strings.ReplaceAll(changed, "\n", ", "))
	booted, err := c.ssh(ctx, node, "cat /proc/sys/kernel/random/boot_id")
	if err != nil {
		return err
	}
	c.markReboot(ctx, node)
	_, _ = c.ssh(ctx, node, "systemctl reboot")
	var now string
	if err := poll(ctx, 10*time.Minute, func() error {
		id, err := c.ssh(ctx, node, "cat /proc/sys/kernel/random/boot_id")
		if err != nil || id == booted {
			return fmt.Errorf("%s has not rebooted yet", node.name)
		}
		now = id
		return nil
	}); err != nil {
		return err
	}
	// The API server reports the node's status from before the reboot until its kubelet reports again
	return poll(ctx, 10*time.Minute, func() error {
		id, err := c.kubectl(ctx, "get", "node", node.name, "-o", "jsonpath={.status.nodeInfo.bootID}")
		if err != nil || id != now {
			return fmt.Errorf("%s's kubelet has not reported since the reboot", node.name)
		}
		return nil
	})
}

// markReboot writes the ConfigMap whose creation time tells NodeRebootedUnexpectedly that this reboot was asked for
// (system/monitoring-system/templates/node-reboot-rule.yaml). Without it the reboot goes on: at worst a false alarm
func (c commands) markReboot(ctx context.Context, node host) {
	name := "node-reboot-" + node.name
	// The switch just restarted this node's k3s: the API can be away for a moment
	if err := poll(ctx, time.Minute, func() error {
		if _, err := c.kubectl(ctx, "-n", markerNamespace, "delete", "configmap", name, "--ignore-not-found"); err != nil {
			return err
		}
		_, err := c.kubectl(ctx, "-n", markerNamespace, "create", "configmap", name)
		return err
	}); err != nil {
		_, _ = fmt.Fprintf(c.progress, "%s: warning: NodeRebootedUnexpectedly may alert on this reboot: %v\n", node.name, err)
	}
}

func (c commands) ready(ctx context.Context, node host) error {
	return poll(ctx, 10*time.Minute, func() error {
		status, err := c.kubectl(ctx, "get", "node", node.name, "-o", `jsonpath={.status.conditions[?(@.type=="Ready")].status}`)
		if err != nil || status != "True" {
			return fmt.Errorf("%s is not Ready", node.name)
		}
		return nil
	})
}

func (c commands) healthy(ctx context.Context) error {
	return poll(ctx, 15*time.Minute, func() error {
		statuses, err := c.kubectl(ctx, "get", "nodes", "-o", `jsonpath={.items[*].status.conditions[?(@.type=="Ready")].status}`)
		if err != nil {
			return err
		}
		for _, status := range strings.Fields(statuses) {
			if status != "True" {
				return fmt.Errorf("a node is not Ready")
			}
		}
		// The node's mon and OSD back first: the CephCluster's health may not have noticed them gone yet
		pods, err := c.kubectl(ctx, "get", "pods", "-A", "-l", "app in (rook-ceph-mon,rook-ceph-osd)",
			"-o", `jsonpath={range .items[*]}{.metadata.name}={.status.conditions[?(@.type=="Ready")].status}{" "}{end}`)
		if err != nil {
			return err
		}
		for _, pod := range strings.Fields(pods) {
			if !strings.HasSuffix(pod, "=True") {
				return fmt.Errorf("Ceph pod %s is not ready", strings.Split(pod, "=")[0])
			}
		}
		// No CephCluster yet (or no rook-ceph at all): nothing more to wait for
		health, err := c.kubectl(ctx, "get", "cephclusters.ceph.rook.io", "-A", "-o", "jsonpath={.items[*].status.ceph.health}")
		if err != nil && !strings.Contains(err.Error(), "the server doesn't have a resource type") {
			return err
		}
		for _, h := range strings.Fields(health) {
			if h != "HEALTH_OK" {
				return fmt.Errorf("Ceph is %s", h)
			}
		}
		return nil
	})
}

func (c commands) settled(ctx context.Context) error {
	var since time.Time
	return poll(ctx, 30*time.Minute, func() error {
		err := c.healthy(ctx)
		if err == nil {
			err = c.unloaded(ctx)
		}
		if err != nil {
			since = time.Time{}
			return err
		}
		if since.IsZero() {
			since = time.Now()
		}
		if held := time.Since(since); held < settleFor {
			return fmt.Errorf("healthy and unloaded for %s of %s", held.Round(time.Second), settleFor)
		}
		return nil
	})
}

// unloaded: every node's one-minute load average at most twice its CPUs
func (c commands) unloaded(ctx context.Context) error {
	nodes, err := c.kubectl(ctx, "get", "nodes", "-o", `jsonpath={range .items[*]}{.metadata.name} {.status.addresses[?(@.type=="InternalIP")].address}{"\n"}{end}`)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(nodes, "\n") {
		var name, address string
		if _, err := fmt.Sscan(line, &name, &address); err != nil {
			return fmt.Errorf("node list %q: %w", line, err)
		}
		out, err := c.output(ctx, "ssh", "-o", "BatchMode=yes", "root@"+address, "cut -d' ' -f1 /proc/loadavg; nproc")
		if err != nil {
			return err
		}
		var load float64
		var cpus int
		if _, err := fmt.Sscan(out, &load, &cpus); err != nil {
			return fmt.Errorf("%s: load %q: %w", name, out, err)
		}
		if load > float64(2*cpus) {
			return fmt.Errorf("%s's load is %.1f on %d CPUs", name, load, cpus)
		}
	}
	return nil
}

func (c commands) uncordon(ctx context.Context, node host) error {
	// After a failed drain the API is often still away (its address moving to another node): one try left the node cordoned
	return poll(ctx, 5*time.Minute, func() error {
		_, err := c.kubectl(ctx, "uncordon", node.name)
		return err
	})
}

// pollInterval is how long poll waits between two checks; a variable so that a test need not wait
var pollInterval = 10 * time.Second

// poll retries check every pollInterval until it succeeds or wait has passed, returning its last error
func poll(ctx context.Context, wait time.Duration, check func() error) error {
	deadline := time.Now().Add(wait)
	for {
		err := check()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(pollInterval):
		}
	}
}
