package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	"github.com/duongle-steven/homelab/test/internal/repo"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Production's hardware (step 12b-1). The specs labelled hardware-proof power nodes off: a routine run against
// production (just test e2e --env production, no --labels) leaves them out, so they run only when asked by label

// wakeNetwork is the nodes' network from config.json (an address and its prefix_length) and the workstation's address
// on it: without one, Wake-on-LAN cannot reach a node that was powered off
func wakeNetwork(ips map[string]string) (local net.IP, network *net.IPNet, err error) {
	raw, err := os.ReadFile(filepath.Join(repo.Root(), "infra", metalEnv(), "cluster", "config.json"))
	if err != nil {
		return nil, nil, err
	}
	var config struct {
		Network struct {
			PrefixLength int `json:"prefix_length"`
		} `json:"network"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, nil, err
	}
	if config.Network.PrefixLength <= 0 || config.Network.PrefixLength > 32 {
		return nil, nil, fmt.Errorf("config.json's network.prefix_length %d", config.Network.PrefixLength)
	}
	mask := net.CIDRMask(config.Network.PrefixLength, 32)
	for _, ip := range ips {
		if v4 := net.ParseIP(ip).To4(); v4 != nil {
			network = &net.IPNet{IP: v4.Mask(mask), Mask: mask}
		}
	}
	if network == nil {
		return nil, nil, fmt.Errorf("no node address")
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, nil, err
	}
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok {
			if v4 := n.IP.To4(); v4 != nil && network.Contains(v4) {
				return v4, network, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("this machine has no address on %s: Wake-on-LAN cannot reach the nodes", network)
}

// wakeOnLAN sends mac's magic packet to the nodes' network's broadcast address and the limited broadcast, from the
// workstation's address on that network
func wakeOnLAN(mac string, ips map[string]string) error {
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return err
	}
	packet := make([]byte, 0, 102)
	for range 6 {
		packet = append(packet, 0xff)
	}
	for range 16 {
		packet = append(packet, hw...)
	}
	local, network, err := wakeNetwork(ips)
	if err != nil {
		return err
	}
	broadcast := make(net.IP, 4)
	for i := range broadcast {
		broadcast[i] = network.IP.To4()[i] | ^network.Mask[i]
	}
	sent := 0
	for _, target := range []net.IP{broadcast, net.IPv4bcast} {
		conn, err := net.DialUDP("udp4", &net.UDPAddr{IP: local}, &net.UDPAddr{IP: target, Port: 9})
		if err != nil {
			GinkgoWriter.Printf("Wake-on-LAN to %s from %s: %v\n", target, local, err)
			continue
		}
		if _, err := conn.Write(packet); err == nil {
			sent++
		}
		conn.Close()
	}
	if sent == 0 {
		return fmt.Errorf("no Wake-on-LAN packet for %s went out from %s", mac, local)
	}
	return nil
}

func bootID(ctx context.Context, node string) string {
	id, _ := kube.Kubectl(ctx, "", "get", "node", node, "-o", "jsonpath={.status.nodeInfo.bootID}")
	return id
}

// timedLookups times two lookups on the far side (a node over SSH, or a pod), so SSH's or kubectl's own time is not
// counted: /proc/uptime has 10 ms steps, enough against a 1 s budget, and busybox's date has no %N
const timedLookups = `ms() { awk '{ print int($1 * 1000) }' /proc/uptime; }
t() { s=$(ms); "$@" >/dev/null 2>&1; e=$(ms); echo $((e - s)); }
t %[1]s nx-%[2]d.example.com
t %[3]s ipv4only.arpa`

// The ISP's modem intercepts every UDP/53 query leaving the LAN and answers negative ones after 6-13 s: the nodes
// resolve over DNS over TLS (strict), and pods through CoreDNS, which forwards to the node's resolved on the node's
// own address (docs/superpowers/specs/2026-11-28-lan-dns-design.md). The testbed's VMs sit behind the same modem
var _ = Describe("NodesResolveQuickly", Label("testbed", "production"), func() {
	It("resolves over DNS over TLS on every node", func(ctx SpecContext) {
		names, ips := metalHosts()
		for _, name := range names {
			out, err := testbedSSH(ctx, ips[name], "resolvectl status")
			Expect(err).NotTo(HaveOccurred(), "%s: %s", name, out)
			Expect(out).To(ContainSubstring("+DNSOverTLS"), name)
			Expect(out).To(ContainSubstring("9.9.9.9#dns.quad9.net"), name)
		}
	})

	It("answers a missing name and a missing AAAA within a second, on the nodes and in a pod", func(ctx SpecContext) {
		check := func(where, out string, err error) {
			GinkgoHelper()
			Expect(err).NotTo(HaveOccurred(), "%s: %s", where, out)
			lines := strings.Split(strings.TrimSpace(out), "\n")
			Expect(lines).To(HaveLen(2), "%s: %s", where, out)
			for i, what := range []string{"an NXDOMAIN", "an AAAA-less name"} {
				ms, err := strconv.Atoi(strings.TrimSpace(lines[i]))
				Expect(err).NotTo(HaveOccurred(), "%s: %s", where, out)
				GinkgoWriter.Printf("%s: %s in %d ms\n", where, what, ms)
				Expect(ms).To(BeNumerically("<", 1000), "%s: %s took %d ms (the modem's interception?)", where, what, ms)
			}
		}
		names, ips := metalHosts()
		for _, name := range names {
			script := fmt.Sprintf(timedLookups, "getent hosts", time.Now().UnixNano(), "getent ahostsv6")
			out, err := testbedSSH(ctx, ips[name], script)
			check(name, out, err)
		}

		namespace := fmt.Sprintf("dns-test-%d", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { _ = kube.DeleteNamespace(ctx, namespace) }, NodeTimeout(5*time.Minute))
		script := fmt.Sprintf(timedLookups, "nslookup", time.Now().UnixNano(), "nslookup -type=AAAA")
		Expect(kube.Apply(ctx, namespace, fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"dns"},"spec":{
			"restartPolicy":"Never","securityContext":{"runAsNonRoot":true,"runAsUser":65534,"seccompProfile":{"type":"RuntimeDefault"}},
			"containers":[{"name":"c","image":"docker.io/library/busybox:1.37.0","command":["sh","-c",%q],
			"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}`,
			script))).To(Succeed())
		waitPodSucceeded(ctx, namespace, "dns")
		out, err := kube.Kubectl(ctx, namespace, "logs", "dns")
		check("a pod", out, err)
	}, SpecTimeout(10*time.Minute))
})

// The API's VIP moves off a node that powers off, and Wake-on-LAN from the workstation brings the node back: it boots to
// the network (BIOS: Wake-on-LAN = Boot to Network), finds no nixie and falls back to its NVMe
var _ = Describe("ProductionVIPMoves", Label("production", "hardware-proof"), Serial, func() {
	It("moves the API's VIP off a powered-off node, and wakes the node by Wake-on-LAN", func(ctx SpecContext) {
		var holder string
		Eventually(ctx, func() string {
			holder, _ = kube.Kubectl(ctx, "kube-system", "get", "lease", "plndr-cp-lock", "-o", "jsonpath={.spec.holderIdentity}")
			return holder
		}).WithTimeout(5*time.Minute).WithPolling(10*time.Second).ShouldNot(BeEmpty(), "no kube-vip leader for the control plane")
		_, ips := metalHosts()
		macs := metalMACs()
		Expect(ips).To(HaveKey(holder))
		booted := bootID(ctx, holder)
		// Wake-on-LAN must be able to reach it before it goes off, or the node stays off (the 12b-1 review)
		_, _, err := wakeNetwork(ips)
		Expect(err).NotTo(HaveOccurred(), "not powering %s off", holder)
		GinkgoWriter.Printf("%s holds the VIP: powering it off\n", holder)
		// The session ends with the machine: its error is expected
		_, _ = testbedSSH(ctx, ips[holder], "systemctl poweroff")
		DeferCleanup(func(ctx SpecContext) {
			Expect(wakeOnLAN(macs[holder], ips)).To(Succeed())
			start := time.Now()
			Eventually(ctx, func() bool { id := bootID(ctx, holder); return id != "" && id != booted }).
				WithTimeout(10*time.Minute).WithPolling(10*time.Second).
				Should(BeTrue(), "%s did not come back after Wake-on-LAN: press its power button, then check its BIOS (Wake-on-LAN = Boot to Network, network boot on)", holder)
			waitNodeReady(ctx, holder, 10*time.Minute)
			GinkgoWriter.Printf("%s came back by Wake-on-LAN in %s\n", holder, time.Since(start).Round(time.Second))
		}, NodeTimeout(25*time.Minute))
		start := time.Now()
		Eventually(ctx, func() string {
			next, _ := kube.Kubectl(ctx, "kube-system", "get", "lease", "plndr-cp-lock", "-o", "jsonpath={.spec.holderIdentity}")
			return next
		}).WithTimeout(3*time.Minute).WithPolling(5*time.Second).ShouldNot(Or(Equal(holder), BeEmpty()), "the VIP did not move off %s", holder)
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, "", "get", "--raw", "/readyz")
			return out
		}).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(Equal("ok"), "the API did not answer through the VIP without %s", holder)
		GinkgoWriter.Printf("the API answered through the VIP %s after %s powered off\n", time.Since(start).Round(time.Second), holder)
	}, SpecTimeout(35*time.Minute))
})

// Every node loses power at once, by a person at the power strip: each boots by itself (BIOS: After Power Loss =
// Previous State), and etcd and the API at its VIP come back. Data written before the cut is checked in 12b-2, with Ceph
var _ = Describe("ProductionPowerCut", Label("production", "hardware-proof"), Serial, func() {
	It("comes back by itself after every node loses power", func(ctx SpecContext) {
		names, _ := metalHosts()
		booted := map[string]string{}
		for _, name := range names {
			waitNodeReady(ctx, name, 5*time.Minute)
			booted[name] = bootID(ctx, name)
		}
		GinkgoWriter.Println("NOW: switch the power strip off, wait 30 seconds, switch it on")
		Eventually(ctx, func() error {
			_, err := kube.Kubectl(ctx, "", "get", "--raw", "/readyz")
			return err
		}).WithTimeout(15*time.Minute).WithPolling(2*time.Second).Should(HaveOccurred(), "the API never went away: was the power cut?")
		cut := time.Now()
		for _, name := range names {
			Eventually(ctx, func() bool { id := bootID(ctx, name); return id != "" && id != booted[name] }).
				WithTimeout(30*time.Minute).WithPolling(10*time.Second).
				Should(BeTrue(), "%s did not boot again by itself: check its BIOS (After Power Loss = Previous State)", name)
			waitNodeReady(ctx, name, 15*time.Minute)
		}
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, "", "get", "--raw", "/readyz")
			return out
		}).WithTimeout(5 * time.Minute).WithPolling(5 * time.Second).Should(Equal("ok"))
		GinkgoWriter.Printf("every node Ready and the API at its VIP %s after the power went\n", time.Since(cut).Round(time.Second))
	}, SpecTimeout(60*time.Minute))
})

// Every node loses power at once with data on the platform (step 12b-2), before any real data: what was acknowledged
// before the cut is read back after it, from OpenBao's raft, Forgejo's PostgreSQL (CloudNativePG on Ceph) and a plain
// Ceph volume. Each scratch write is removed when the spec ends, passed or not
var _ = Describe("ProductionPowerCutWithData", Label("production", "hardware-proof"), Serial, func() {
	It("keeps what was acknowledged before every node lost power", func(ctx SpecContext) {
		names, _ := metalHosts()
		booted := map[string]string{}
		for _, name := range names {
			waitNodeReady(ctx, name, 5*time.Minute)
			booted[name] = bootID(ctx, name)
		}
		marker := fmt.Sprint("power-cut-", time.Now().UnixNano())

		// Each scratch write's cleanup is registered before the write and retried: this runs on production, where
		// scratch data must not stay behind even when the cluster has not recovered by the time the spec gives up
		cleanup := func(what, byHand string, try func(context.Context) error) {
			DeferCleanup(func(ctx SpecContext) {
				var last error
				done := false
				for deadline := time.Now().Add(8 * time.Minute); time.Now().Before(deadline); {
					if last = try(ctx); last == nil {
						done = true
						break
					}
					sleep(ctx, 20*time.Second)
				}
				if !done {
					GinkgoWriter.Printf("CLEANUP FAILED for %s (%v): remove it by hand: %s\n", what, last, byHand)
				}
			}, NodeTimeout(10*time.Minute))
		}

		// OpenBao (raft on its volume)
		cleanup("OpenBao's secret/scratch/power-cut", "bao kv metadata delete secret/scratch/power-cut (admin role)", func(ctx context.Context) error {
			if out, err := bao(ctx, "admin", "openbao", "openbao-admin", "kv", "metadata", "delete", "secret/scratch/power-cut"); err != nil {
				return fmt.Errorf("%v: %s", err, out)
			}
			return nil
		})
		admin(ctx, "kv", "put", "secret/scratch/power-cut", "value="+marker)

		// Forgejo's PostgreSQL: a scratch table, committed, on the primary
		psql := func(ctx context.Context, query string) (string, error) {
			primary, err := kube.Kubectl(ctx, "forgejo", "get", "pods", "-l", "cnpg.io/cluster=forgejo-db,cnpg.io/instanceRole=primary",
				"-o", "jsonpath={.items[0].metadata.name}")
			if err != nil || primary == "" {
				return primary, fmt.Errorf("no primary of forgejo-db: %v", err)
			}
			return kube.Kubectl(ctx, "forgejo", "exec", primary, "-c", "postgres", "--", "psql", "-tAc", query)
		}
		// In database postgres of forgejo-db (the superuser's, over peer auth): the same data directory and WAL on Ceph as
		// Forgejo's own database, without touching it
		cleanup("forgejo-db's table power_cut", "kubectl -n forgejo exec <primary> -c postgres -- psql -c 'DROP TABLE power_cut'",
			func(ctx context.Context) error { _, err := psql(ctx, "DROP TABLE IF EXISTS power_cut"); return err })
		_, err := psql(ctx, fmt.Sprintf("CREATE TABLE power_cut (marker text); INSERT INTO power_cut VALUES ('%s')", marker))
		Expect(err).NotTo(HaveOccurred())

		// A plain Ceph volume, written and synced
		ns := fmt.Sprintf("power-cut-%d", time.Now().Unix())
		cleanup("namespace "+ns, "kubectl delete namespace "+ns, func(ctx context.Context) error { return kube.DeleteNamespace(ctx, ns) })
		Expect(kube.CreateNamespace(ctx, ns)).To(Succeed())
		Expect(kube.Apply(ctx, ns, `{"apiVersion":"v1","kind":"PersistentVolumeClaim","metadata":{"name":"data","labels":{"homelab/backup":"none"}},
			"spec":{"accessModes":["ReadWriteOnce"],"resources":{"requests":{"storage":"1Gi"}}}}`)).To(Succeed())
		volumePod := func(name, command string) string {
			return fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":%q},"spec":{"restartPolicy":"Never",
				"securityContext":{"runAsNonRoot":true,"runAsUser":65534,"fsGroup":65534,"seccompProfile":{"type":"RuntimeDefault"}},
				"containers":[{"name":"c","image":"docker.io/library/busybox:1.37.0","command":["sh","-c",%q],
				"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}},
				"volumeMounts":[{"name":"data","mountPath":"/data"}]}],
				"volumes":[{"name":"data","persistentVolumeClaim":{"claimName":"data"}}]}}`, name, command)
		}
		Expect(kube.Apply(ctx, ns, volumePod("writer", "echo "+marker+" > /data/marker && sync"))).To(Succeed())
		waitPodSucceeded(ctx, ns, "writer")
		_, _ = kube.Kubectl(ctx, ns, "delete", "pod", "writer")

		GinkgoWriter.Println("NOW: switch the power strip off, wait 30 seconds, switch it on")
		Eventually(ctx, func() error {
			_, err := kube.Kubectl(ctx, "", "get", "--raw", "/readyz")
			return err
		}).WithTimeout(15*time.Minute).WithPolling(2*time.Second).Should(HaveOccurred(), "the API never went away: was the power cut?")
		cut := time.Now()
		for _, name := range names {
			Eventually(ctx, func() bool { id := bootID(ctx, name); return id != "" && id != booted[name] }).
				WithTimeout(30*time.Minute).WithPolling(10*time.Second).
				Should(BeTrue(), "%s did not boot again by itself: check its BIOS (After Power Loss = Previous State)", name)
			waitNodeReady(ctx, name, 15*time.Minute)
		}
		// The API first reports what it knew before the cut: wait for every pod of what holds the data to be ready again
		for _, namespace := range []string{"rook-ceph", "openbao", "forgejo", "kube-system", "istio-system"} {
			Eventually(ctx, func() string {
				// A Job's pod that ended (a watchdog run the cut stopped) is not waited for
				out, _ := kube.Kubectl(ctx, namespace, "get", "pods", "--field-selector=status.phase!=Succeeded,status.phase!=Failed", "-o",
					`jsonpath={range .items[*]}{.metadata.name}{" "}{.status.conditions[?(@.type=="Ready")].status}{"\n"}{end}`)
				var waiting []string
				for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
					// Every pod Ready, a Pending one too (no Ready condition yet)
					if fields := strings.Fields(line); len(fields) > 0 && (len(fields) < 2 || fields[1] != "True") {
						waiting = append(waiting, line)
					}
				}
				return strings.Join(waiting, "; ")
			}).WithTimeout(30*time.Minute).WithPolling(15*time.Second).Should(BeEmpty(), "pods in %s not ready", namespace)
		}
		GinkgoWriter.Printf("every node and every pod holding data ready %s after the power went\n", time.Since(cut).Round(time.Second))

		Expect(admin(ctx, "kv", "get", "-field=value", "secret/scratch/power-cut")).To(Equal(marker), "OpenBao's secret")
		Eventually(ctx, func() (string, error) { return psql(ctx, "SELECT marker FROM power_cut") }).
			WithTimeout(10*time.Minute).WithPolling(15*time.Second).Should(Equal(marker), "Forgejo's PostgreSQL")
		Expect(kube.Apply(ctx, ns, volumePod("reader", "cat /data/marker"))).To(Succeed())
		waitPodSucceeded(ctx, ns, "reader")
		got, err := kube.Kubectl(ctx, ns, "logs", "reader")
		Expect(err).NotTo(HaveOccurred())
		Expect(strings.TrimSpace(got)).To(Equal(marker), "the Ceph volume")
	}, SpecTimeout(90*time.Minute))
})
