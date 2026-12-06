package offline

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeKubectl answers the watchdog's queries from files and records deletions.
const fakeKubectl = `#!/bin/sh
printf '%s\n' "$*" >> "$FIXTURES/calls"
case "$*" in
  *"delete pod"*) printf '%s\n' "$*" >> "$FIXTURES/deleted"; [ ! -e "$FIXTURES/delete-fails" ] ;;
  *app=ztunnel*) cat "$FIXTURES/ztunnel" ;;
  *istio-cni-node*) node=$(echo "$*" | sed -n 's/.*spec.nodeName=\([^ ]*\).*/\1/p'); cat "$FIXTURES/cni-$node" 2>/dev/null ;;
  *FailedCreatePodSandBox*) [ ! -e "$FIXTURES/events-fail" ] && cat "$FIXTURES/events" 2>/dev/null ;;
  *status.phase=Pending*) cat "$FIXTURES/pending" 2>/dev/null ;;
esac
`

// watchdogCluster is what the fake kubectl serves: ztunnel lines ("name node ready startedAt"), istio-cni lines per
// node ("name startedAt"), FailedCreatePodSandBox events ("namespace/name lastTimestamp message") and Pending pods
// ("namespace/name nodeName creationTimestamp PodReadyToStartContainers"); eventsFail and deleteFails make those
// kubectl calls fail
type watchdogCluster struct {
	ztunnel     string
	cni         map[string]string
	events      string
	pending     string
	eventsFail  bool
	deleteFails bool
}

// runWatchdog runs system/istio-system/files/cni-watchdog.sh against the cluster and returns the kubectl deletions it
// made and the number of kubectl calls.
func runWatchdog(t *testing.T, c watchdogCluster) (string, int) {
	dir := t.TempDir()
	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "kubectl"), []byte(fakeKubectl), 0o755))
	write("ztunnel", c.ztunnel)
	write("events", c.events)
	for node, lines := range c.cni {
		write("cni-"+node, lines)
	}
	write("pending", c.pending)
	if c.eventsFail {
		write("events-fail", "")
	}
	if c.deleteFails {
		write("delete-fails", "")
	}
	cmd := exec.Command("sh", repo.Root()+"/system/istio-system/files/cni-watchdog.sh")
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "FIXTURES="+dir, "NOT_READY_SECONDS=180")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "watchdog failed:\n%s", out)
	deleted, _ := os.ReadFile(filepath.Join(dir, "deleted"))
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	return strings.TrimSpace(string(deleted)), strings.Count(string(calls), "\n")
}

// micro is ago with an event's microseconds, as eventTime carries them
func micro(seconds int) string {
	return time.Now().UTC().Add(-time.Duration(seconds) * time.Second).Format("2006-01-02T15:04:05.000000Z")
}

func ago(seconds int) string {
	return time.Now().UTC().Add(-time.Duration(seconds) * time.Second).Format(time.RFC3339)
}

func TestIstioCNIWatchdog(t *testing.T) {
	cniA := map[string]string{"node-a": "istio-cni-a " + ago(300) + "\n"}
	failed := `plugin type="istio-cni" name="istio-cni" failed (add): istio-cni cmdAdd failed to contact node Istio CNI agent`
	stuck := "default/web node-a " + ago(400) + " False\n"
	deleteCNI := "-n istio-system delete pod istio-cni-a --wait=false --ignore-not-found"
	for _, c := range []struct {
		name    string
		cluster watchdogCluster
		deleted string
	}{
		{"not ready after istio-cni's restart: both", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a false %s\n", ago(600)), cni: cniA}, "-n istio-system delete pod istio-cni-a ztunnel-a --wait=false --ignore-not-found"},
		{"stuck node", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a false %s\n", ago(300)), cni: cniA}, deleteCNI},
		{"ztunnel just started", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a false %s\n", ago(60)), cni: cniA}, ""},
		{"ztunnel ready", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(300)), cni: cniA}, ""},
		{"istio-cni just restarted", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a false %s\n", ago(300)), cni: map[string]string{"node-a": "istio-cni-a " + ago(60) + "\n"}}, ""},
		{"ztunnel not running", watchdogCluster{ztunnel: "ztunnel-a node-a false \n", cni: cniA}, ""},
		{"no istio-cni pod", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a false %s\nztunnel-b node-b false %s\n", ago(300), ago(300)), cni: map[string]string{"node-b": "istio-cni-b " + ago(300) + "\n"}}, "-n istio-system delete pod istio-cni-b --wait=false --ignore-not-found"},
		{"unparsable start time", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a false garbage\nztunnel-b node-b false %s\n", ago(300)), cni: map[string]string{"node-a": "istio-cni-a " + ago(300) + "\n", "node-b": "istio-cni-b " + ago(300) + "\n"}}, "-n istio-system delete pod istio-cni-b --wait=false --ignore-not-found"},
		{"only the stuck node", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\nztunnel-b node-b false %s\n", ago(300), ago(300)), cni: map[string]string{"node-a": "istio-cni-a " + ago(300) + "\n", "node-b": "istio-cni-b " + ago(300) + "\n"}}, "-n istio-system delete pod istio-cni-b --wait=false --ignore-not-found"},
		// ztunnel Ready while pods cannot get their sandbox (12a-3, 15f)
		{"stuck pods, ztunnel ready", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: map[string]string{"node-a": "istio-cni-a " + ago(500) + "\n"}, events: "default/web " + ago(30) + ",null " + failed + "\n", pending: stuck}, deleteCNI},
		{"stuck pods, istio-cni restarted after ztunnel: both", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(600)), cni: cniA, events: "default/web " + ago(30) + ",null " + failed + "\n", pending: stuck}, "-n istio-system delete pod istio-cni-a ztunnel-a --wait=false --ignore-not-found"},
		{"stuck pods, ztunnel just restarted", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(60)), cni: cniA, events: "default/web " + ago(30) + ",null " + failed + "\n", pending: stuck}, ""},
		{"old event", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: cniA, events: "default/web " + ago(600) + ",null " + failed + "\n", pending: stuck}, ""},
		{"another plugin", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: cniA, events: "default/web " + ago(30) + `,null plugin type="flannel" name="cbr0" failed (add): no IP addresses available` + "\n", pending: stuck}, ""},
		{"pod running", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: cniA, events: "default/web " + ago(30) + ",null " + failed + "\n", pending: ""}, ""},
		{"young pod", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: cniA, events: "default/web " + ago(30) + ",null " + failed + "\n", pending: "default/web node-a " + ago(60) + " False\n"}, ""},
		{"stuck pods on another node", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: cniA, events: "default/web " + ago(30) + ",null " + failed + "\n", pending: "default/web node-b " + ago(400) + " False\n"}, ""},
		// Its sandbox exists: Pending for an init container or an image pull, after one CNI failure in the window
		{"sandbox ready, still pending", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: cniA, events: "default/web " + ago(30) + ",null " + failed + "\n", pending: "default/web node-a " + ago(400) + " True\n"}, ""},
		// An event recorded with eventTime only (kubectl prints the unset lastTimestamp as nothing or null), with its fraction
		{"eventTime only", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: map[string]string{"node-a": "istio-cni-a " + ago(500) + "\n"}, events: "default/web ," + micro(30) + " " + failed + "\n", pending: stuck}, deleteCNI},
		{"eventTime only, null lastTimestamp", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: map[string]string{"node-a": "istio-cni-a " + ago(500) + "\n"}, events: "default/web null," + micro(30) + " " + failed + "\n", pending: stuck}, deleteCNI},
		// The events cannot be listed: ztunnel's readiness still counts
		{"events fail, ztunnel not ready", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a false %s\n", ago(300)), cni: cniA, eventsFail: true}, deleteCNI},
		{"same name, another namespace", watchdogCluster{ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)), cni: cniA, events: "other/web " + ago(30) + ",null " + failed + "\n", pending: stuck}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			deleted, _ := runWatchdog(t, c.cluster)
			assert.Equal(t, c.deleted, deleted)
		})
	}
}

// A failed deletion on one node (its pod already gone) is logged and the later nodes are still cleared
func TestIstioCNIWatchdogDeleteFails(t *testing.T) {
	deleted, _ := runWatchdog(t, watchdogCluster{
		ztunnel:     fmt.Sprintf("ztunnel-a node-a false %s\nztunnel-b node-b false %s\n", ago(300), ago(300)),
		cni:         map[string]string{"node-a": "istio-cni-a " + ago(300) + "\n", "node-b": "istio-cni-b " + ago(300) + "\n"},
		deleteFails: true,
	})
	assert.Equal(t, "-n istio-system delete pod istio-cni-a --wait=false --ignore-not-found\n-n istio-system delete pod istio-cni-b --wait=false --ignore-not-found", deleted)
}

// After a power cut, hundreds of sandbox events: the watchdog asks the API a fixed number of times, so its Job ends
// well within its 50 s deadline
func TestIstioCNIWatchdogFewCalls(t *testing.T) {
	failed := `plugin type="istio-cni" name="istio-cni" failed (add): istio-cni cmdAdd failed to contact node Istio CNI agent`
	var events, pending strings.Builder
	for i := 0; i < 50; i++ {
		for j := 0; j < 5; j++ {
			fmt.Fprintf(&events, "default/web-%d %s,null %s\n", i, ago(30+j), failed)
		}
		fmt.Fprintf(&pending, "default/web-%d node-a %s False\n", i, ago(400))
	}
	deleted, calls := runWatchdog(t, watchdogCluster{
		ztunnel: fmt.Sprintf("ztunnel-a node-a true %s\n", ago(400)),
		cni:     map[string]string{"node-a": "istio-cni-a " + ago(500) + "\n"},
		events:  events.String(), pending: pending.String(),
	})
	assert.Equal(t, "-n istio-system delete pod istio-cni-a --wait=false --ignore-not-found", deleted)
	assert.LessOrEqual(t, calls, 5, "one call per query, not per event or pod")
}

// istio-cni writes each pod's redirection with native nftables, not iptables: iptables-nft-restore runs under the
// node-wide xtables lock, so after a node restart every meshed pod's add queued behind the others and, past about 33
// on one node, all of them missed the CNI plugin's hard-coded 5 s, were torn down and retried, and the mesh never
// recovered (2026-11-14, the sandbox's power cut). nftables commits per network namespace. On k3s it needs Istio 1.32
// (istio#61078, fixed by istio#61079)
func TestCNINativeNftables(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		assert.Equal(t, "true", renderVelero(t, "system/istio-system", env,
			`select(.kind == "ConfigMap" and .metadata.name == "istio-cni-config") | .data.NATIVE_NFTABLES`), env)
	}
}
