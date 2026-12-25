package cluster

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeUpgrader struct {
	current    map[string]bool
	unenrolled map[string]bool      // installed by nixie, never enrolled
	backends   map[string][2]string // flannel's backend: running, wanted (the same when absent)
	unhealthy  string               // healthy fails after this node's upgrade
	sick       bool                 // healthy and settled always fail: the cluster is degraded already
	drainFails string               // drain fails on this node
	calls      []string
}

func (f *fakeUpgrader) record(call string) { f.calls = append(f.calls, call) }

func (f *fakeUpgrader) isCurrent(_ context.Context, node host) (bool, error) {
	f.record("current " + node.name)
	return f.current[node.name], nil
}
func (f *fakeUpgrader) enrolled(_ context.Context, node host) (bool, error) {
	return !f.unenrolled[node.name], nil
}
func (f *fakeUpgrader) backend(_ context.Context, node host) (string, string, error) {
	if b, ok := f.backends[node.name]; ok {
		return b[0], b[1], nil
	}
	return "vxlan", "vxlan", nil
}
func (f *fakeUpgrader) drain(_ context.Context, node host) error {
	f.record("drain " + node.name)
	if node.name == f.drainFails {
		return errors.New("connection reset by peer")
	}
	return nil
}
func (f *fakeUpgrader) rebuild(_ context.Context, node host) error {
	f.record("rebuild " + node.name)
	return nil
}
func (f *fakeUpgrader) ready(_ context.Context, node host) error {
	f.record("ready " + node.name)
	return nil
}
func (f *fakeUpgrader) healthy(context.Context) error {
	last := f.calls[len(f.calls)-1]
	f.record("healthy")
	if f.sick || (f.unhealthy != "" && last == "uncordon "+f.unhealthy) {
		return errors.New("Ceph HEALTH_WARN")
	}
	return nil
}
func (f *fakeUpgrader) settled(context.Context) error {
	f.record("settled")
	if f.sick {
		return errors.New("Ceph HEALTH_WARN")
	}
	return nil
}
func (f *fakeUpgrader) uncordon(_ context.Context, node host) error {
	f.record("uncordon " + node.name)
	return nil
}

func upgradeFixture() config {
	node := func(name, ip string) host { return host{name, netip.MustParseAddrPort(ip + ":22")} }
	return config{seed: node("node-a", "192.0.2.11"), joiners: []host{node("node-b", "192.0.2.12"), node("node-c", "192.0.2.13")}}
}

// A node already running its flake's system is left alone: no drain, no rebuild
func TestUpgradeSkipsCurrentNodes(t *testing.T) {
	f := &fakeUpgrader{current: map[string]bool{"node-a": true, "node-b": true, "node-c": true}}
	if err := upgrade(t.Context(), upgradeFixture(), f, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, call := range f.calls {
		if !strings.HasPrefix(call, "current ") {
			t.Fatalf("touched a current node: %v", f.calls)
		}
	}
}

// One node at a time, the cluster's initializer first: the cluster settled before each is drained (nodes just
// woken or rebooted are Ready and healthy long before their load comes down), each drained, rebuilt, back Ready and
// uncordoned, and the cluster healthy again before the next is touched (the node's own Ceph mon and OSD come back only
// once it is uncordoned)
func TestUpgradeOneAtATime(t *testing.T) {
	f := &fakeUpgrader{current: map[string]bool{"node-b": true}}
	if err := upgrade(t.Context(), upgradeFixture(), f, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"current node-a", "settled", "drain node-a", "rebuild node-a", "ready node-a", "uncordon node-a", "healthy",
		"current node-b",
		"current node-c", "settled", "drain node-c", "rebuild node-c", "ready node-c", "uncordon node-c", "healthy",
	}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("calls\n got %v\nwant %v", f.calls, want)
	}
}

// An unhealthy cluster after a node's rebuild stops the upgrade there: the next is untouched, and the error names the
// node
func TestUpgradeStopsOnUnhealthy(t *testing.T) {
	f := &fakeUpgrader{unhealthy: "node-a"}
	err := upgrade(t.Context(), upgradeFixture(), f, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "node-a") {
		t.Fatalf("error %v, want one naming node-a", err)
	}
	for _, call := range f.calls {
		if strings.HasSuffix(call, "node-b") {
			t.Fatalf("went on after an unhealthy cluster: %v", f.calls)
		}
	}
}

// A cluster already unhealthy (a failed run left a node down, say) is never made worse: the next node that needs an
// upgrade is not drained
func TestUpgradeWaitsForHealthBeforeDraining(t *testing.T) {
	f := &fakeUpgrader{current: map[string]bool{"node-a": true}, sick: true}
	if err := upgrade(t.Context(), upgradeFixture(), f, io.Discard); err == nil {
		t.Fatal("upgraded a degraded cluster")
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "drain ") {
			t.Fatalf("drained a node of a degraded cluster: %v", f.calls)
		}
	}
}

// A joiner nixie installed but enroll never reached (a run that failed between them) has no k3s running and is no
// node of the cluster: it is rebuilt without the drain or the health gates, and enroll then joins it with the new
// system; gating on it would stop the upgrade, and so the enroll after it, for good (the G2 review)
func TestUpgradeRebuildsAnUnenrolledJoiner(t *testing.T) {
	f := &fakeUpgrader{current: map[string]bool{"node-a": true, "node-b": true}, unenrolled: map[string]bool{"node-c": true}, sick: true}
	if err := upgrade(t.Context(), upgradeFixture(), f, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{"current node-a", "current node-b", "current node-c", "rebuild node-c"}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

// k3s changes flannel's backend only when every node has it at once: rolled one node at a time, the nodes on the old
// backend and those on the new one cannot reach each other's pods. The upgrade refuses before touching anything
// (G12: production is reinstalled instead)
func TestUpgradeRefusesABackendChange(t *testing.T) {
	f := &fakeUpgrader{backends: map[string][2]string{"node-a": {"vxlan", "wireguard-native"}}}
	err := upgrade(t.Context(), upgradeFixture(), f, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "flannel backend changes from vxlan to wireguard-native") ||
		!strings.Contains(err.Error(), "reinstall") {
		t.Fatalf("err = %v, want a refusal naming both backends and the reinstall", err)
	}
	if want := []string{"current node-a"}; !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %v, want %v: nothing drained, rebuilt or waited for", f.calls, want)
	}
}

// A drain that fails (an API reset) uncordons the node again: left cordoned, its pinned Ceph mon could not schedule and
// the next run's health gate would refuse for good (the LAN DNS step's testbed run)
func TestUpgradeUncordonsAFailedDrain(t *testing.T) {
	f := &fakeUpgrader{drainFails: "node-a"}
	err := upgrade(t.Context(), upgradeFixture(), f, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "node-a: drain") || !strings.Contains(err.Error(), "uncordoned") {
		t.Fatalf("err = %v, want the drain's failure naming node-a and the uncordon", err)
	}
	want := []string{"current node-a", "settled", "drain node-a", "uncordon node-a"}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

// The settle gate comes before every drain: the node upgraded just before has only now rebooted, and draining the next
// under that load made k3s lose its leases and the API's address move away mid-drain (NixOS 26.11's testbed runs)
func TestUpgradeSettlesBeforeEveryDrain(t *testing.T) {
	f := &fakeUpgrader{}
	if err := upgrade(t.Context(), upgradeFixture(), f, io.Discard); err != nil {
		t.Fatal(err)
	}
	drains := 0
	for i, call := range f.calls {
		if strings.HasPrefix(call, "drain ") {
			drains++
			if i == 0 || f.calls[i-1] != "settled" {
				t.Fatalf("%s without a settled cluster right before it: %v", call, f.calls)
			}
		}
	}
	if drains != 3 {
		t.Fatalf("%d drains, want 3: %v", drains, f.calls)
	}
}

// The API that failed a drain is often still away when the uncordon after it runs: it is tried again until it answers
func TestUncordonWaitsForTheAPI(t *testing.T) {
	dir := t.TempDir()
	// Fails twice, then works
	script := `#!/bin/sh
echo "$@" >> "` + dir + `/calls"
[ "$(wc -l < "` + dir + `/calls")" -ge 3 ] || { echo "no route to host" >&2; exit 1; }
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	interval := pollInterval
	pollInterval = time.Millisecond
	t.Cleanup(func() { pollInterval = interval })
	c := commands{kubeconfig: "kubeconfig.yaml", progress: io.Discard}
	if err := c.uncordon(t.Context(), upgradeFixture().seed); err != nil {
		t.Fatal(err)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(calls), "uncordon node-a"); n != 3 {
		t.Fatalf("%d uncordon calls, want 3:\n%s", n, calls)
	}
}

// The marker is made anew before each reboot (its creation time is what the alert reads), and a cluster that refuses it
// does not stop the upgrade
func TestMarkReboot(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
echo "$@" >> "` + dir + `/calls"
[ ! -e "` + dir + `/fail" ] || { echo "no route to host" >&2; exit 1; }
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var progress strings.Builder
	c := commands{kubeconfig: "k", progress: &progress}
	c.markReboot(t.Context(), upgradeFixture().seed)
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	want := "--kubeconfig k -n kube-system delete configmap node-reboot-node-a --ignore-not-found\n" +
		"--kubeconfig k -n kube-system create configmap node-reboot-node-a\n"
	if string(calls) != want || progress.String() != "" {
		t.Fatalf("calls:\n%sprogress: %s\nwant:\n%s", calls, progress.String(), want)
	}
	if err := os.WriteFile(filepath.Join(dir, "fail"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second) // instead of the minute it tries for
	defer cancel()
	c.markReboot(ctx, upgradeFixture().seed)
	if !strings.Contains(progress.String(), "warning") || !strings.Contains(progress.String(), "no route to host") {
		t.Fatalf("progress %q, want a warning with kubectl's error", progress.String())
	}
}
