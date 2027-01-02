package e2e

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/clusterscan"
	"github.com/duongle-steven/homelab/test/internal/kube"
	"github.com/duongle-steven/homelab/test/internal/repo"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The testbed's specs (label testbed) run against its three NixOS VMs (just testbed: ENV=testbed); those labelled
// production too run against production's machines (step 12b-1)

// metalEnv is the environment whose nodes the specs reach: testbed or production (ENV, from just test e2e --env); any
// other fails the spec
func metalEnv() string {
	GinkgoHelper()
	switch env := suiteEnv(); env {
	case "testbed", "production":
		return env
	default:
		Fail(fmt.Sprintf("ENV=%q: the nodes' specs run on the testbed or production (just test e2e --env)", env))
		return ""
	}
}

// metalHosts reads the nodes' names and addresses (infra/<env>/metal/hosts.json), sorted by name
func metalHosts() (names []string, ips map[string]string) {
	GinkgoHelper()
	ips = map[string]string{}
	for name, host := range readMetalHosts() {
		names = append(names, name)
		ips[name] = host.IP
	}
	sort.Strings(names)
	return names, ips
}

// metalMACs reads the nodes' MAC addresses, by name (Wake-on-LAN)
func metalMACs() map[string]string {
	GinkgoHelper()
	macs := map[string]string{}
	for name, host := range readMetalHosts() {
		macs[name] = host.MAC
	}
	return macs
}

type metalHost struct {
	IP  string `json:"ip"`
	MAC string `json:"mac_address"`
}

func readMetalHosts() map[string]metalHost {
	GinkgoHelper()
	raw, err := os.ReadFile(filepath.Join(repo.Root(), "infra", metalEnv(), "metal", "hosts.json"))
	Expect(err).NotTo(HaveOccurred())
	var hosts map[string]metalHost
	Expect(json.Unmarshal(raw, &hosts)).To(Succeed())
	return hosts
}

func testbedSSH(ctx context.Context, ip, command string) (string, error) {
	out, err := groupCommand(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "root@"+ip, command).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func virsh(ctx context.Context, args ...string) string {
	GinkgoHelper()
	out, err := groupCommand(ctx, "virsh", append([]string{"-c", "qemu:///system"}, args...)...).CombinedOutput()
	Expect(err).NotTo(HaveOccurred(), string(out))
	return strings.TrimSpace(string(out))
}

// domstate reports a VM's state without failing the spec: it runs inside Eventually's condition
func domstate(ctx context.Context, name string) string {
	out, _ := groupCommand(ctx, "virsh", "-c", "qemu:///system", "domstate", name).Output()
	return strings.TrimSpace(string(out))
}

// waitNodeReady waits until node reports Ready
func waitNodeReady(ctx context.Context, node string, wait time.Duration) {
	GinkgoHelper()
	Eventually(ctx, func() string {
		out, _ := kube.Kubectl(ctx, "", "get", "node", node, "-o", `jsonpath={.status.conditions[?(@.type=="Ready")].status}`)
		return out
	}).WithTimeout(wait).WithPolling(10*time.Second).Should(Equal("True"), "%s is not Ready", node)
}

// testbedList is the root ApplicationSet's directory list for the testbed
func testbedList(ctx context.Context) []string {
	GinkgoHelper()
	listed, err := groupCommand(ctx, "yq", `.argocd-apps.applicationsets.root.generators | .. | select(has("directories")) | .directories[].path`,
		filepath.Join(repo.Root(), "system/argocd/values-testbed.yaml")).Output()
	Expect(err).NotTo(HaveOccurred())
	return strings.Fields(string(listed))
}

// Before the other specs read the running result: every Application the list names has synced this commit and is
// healthy. Without this a change Argo CD has not reached yet, or a sync that failed, would be marked as proved
var _ = Describe("TestbedSynced", Label("testbed", "proof"), func() {
	It("synced this commit", func(ctx SpecContext) {
		head, err := groupCommand(ctx, "git", "-C", repo.Root(), "rev-parse", "HEAD").Output()
		Expect(err).NotTo(HaveOccurred())
		commit := strings.TrimSpace(string(head))
		var want []string
		for _, path := range testbedList(ctx) {
			want = append(want, filepath.Base(path))
		}
		Expect(want).NotTo(BeEmpty())
		var waiting []string
		Eventually(ctx, func() bool {
			waiting = nil
			for _, name := range want {
				var app struct {
					Status struct {
						Sync struct {
							Status    string   `json:"status"`
							Revision  string   `json:"revision"`
							Revisions []string `json:"revisions"`
						} `json:"sync"`
						Health struct {
							Status string `json:"status"`
						} `json:"health"`
					} `json:"status"`
				}
				if kube.GetJSON(ctx, "argocd", &app, "application", name) != nil {
					waiting = append(waiting, name+": not read")
					continue
				}
				revisions := append(app.Status.Sync.Revisions, app.Status.Sync.Revision)
				atCommit := false
				for _, revision := range revisions {
					atCommit = atCommit || revision == commit
				}
				if app.Status.Sync.Status != "Synced" || app.Status.Health.Status != "Healthy" || !atCommit {
					waiting = append(waiting, fmt.Sprintf("%s: %s %s %v", name, app.Status.Sync.Status, app.Status.Health.Status, revisions))
				}
			}
			return len(waiting) == 0
		}).WithTimeout(35*time.Minute).WithPolling(15*time.Second).Should(BeTrue(), func() string {
			return fmt.Sprintf("still waiting: %v", waiting)
		})
	}, SpecTimeout(40*time.Minute))
})

// TestbedSecretsEncrypted reads a Secret raw from etcd on a node (TestSecretIsEncrypted proves the check can fail).
// Only etcdctl's stdout: ssh's warnings would hide the prefix
var _ = Describe("TestbedSecretsEncrypted", Label("testbed", "production", "proof"), func() {
	It("encrypts Secrets in etcd", func(ctx SpecContext) {
		names, ips := metalHosts()
		random := make([]byte, 16)
		_, err := rand.Read(random)
		Expect(err).NotTo(HaveOccurred())
		value, name := hex.EncodeToString(random), "secrets-encrypted-test"
		DeferCleanup(func(ctx SpecContext) {
			_, _ = kube.Kubectl(ctx, "kube-system", "delete", "secret", name, "--ignore-not-found")
		}, NodeTimeout(time.Minute))
		Expect(kube.Apply(ctx, "kube-system", fmt.Sprintf(`apiVersion: v1
kind: Secret
metadata: {name: %s}
stringData: {value: %s}
`, name, value))).To(Succeed())

		tls := "/var/lib/rancher/k3s/server/tls/etcd"
		raw, err := groupCommand(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "root@"+ips[names[0]],
			fmt.Sprintf("etcdctl --endpoints https://127.0.0.1:2379 --cacert %[1]s/server-ca.crt --cert %[1]s/server-client.crt --key %[1]s/server-client.key get /registry/secrets/kube-system/%[2]s --print-value-only", tls, name)).Output()
		Expect(err).NotTo(HaveOccurred())
		Expect(clusterscan.SecretIsEncrypted(raw, value)).To(Succeed())
	}, SpecTimeout(10*time.Minute))
})

// Three k3s servers, each an etcd member that sees a leader
var _ = Describe("TestbedNodes", Label("testbed", "production", "proof"), func() {
	It("runs three etcd members with a leader", func(ctx SpecContext) {
		names, ips := metalHosts()
		Expect(names).To(HaveLen(3))
		for _, name := range names {
			waitNodeReady(ctx, name, 5*time.Minute)
			roles, err := kube.Kubectl(ctx, "", "get", "node", name, "-o", "jsonpath={.metadata.labels}")
			Expect(err).NotTo(HaveOccurred())
			Expect(roles).To(ContainSubstring(`"node-role.kubernetes.io/control-plane":"true"`), name)
			Expect(roles).To(ContainSubstring(`"node-role.kubernetes.io/etcd":"true"`), name)
			metrics, err := testbedSSH(ctx, ips[name], "curl -s http://127.0.0.1:2381/metrics | grep '^etcd_server_has_leader '")
			Expect(err).NotTo(HaveOccurred(), metrics)
			Expect(metrics).To(Equal("etcd_server_has_leader 1"), name)
		}
	}, SpecTimeout(20*time.Minute))

	// A frozen node resets itself (infra/_modules/metal/flake/configuration.nix); the reset itself is tried by hand
	// (docs/how-to/operate/power.md)
	It("feeds the chipset's watchdog", func(ctx SpecContext) {
		names, ips := metalHosts()
		for _, name := range names {
			out, err := testbedSSH(ctx, ips[name], "cat /sys/class/watchdog/watchdog0/identity /sys/class/watchdog/watchdog0/state /sys/class/watchdog/watchdog0/timeout")
			Expect(err).NotTo(HaveOccurred(), out)
			Expect(strings.Fields(out)).To(Equal([]string{"iTCO_wdt", "active", "120"}), name)
		}
	}, SpecTimeout(2*time.Minute))

	// A node drained or lost takes one of them (system/istio-system/templates/coredns-replicas.yaml)
	It("answers the cluster's DNS from two nodes", func(ctx SpecContext) {
		Eventually(ctx, func() (map[string]bool, error) {
			out, err := kube.Kubectl(ctx, "kube-system", "get", "endpointslices", "-l", "kubernetes.io/service-name=kube-dns",
				"-o", `jsonpath={range .items[*].endpoints[?(@.conditions.ready==true)]}{.nodeName}{"\n"}{end}`)
			nodes := map[string]bool{}
			for _, node := range strings.Fields(out) {
				nodes[node] = true
			}
			return nodes, err
		}).WithTimeout(5*time.Minute).WithPolling(10*time.Second).Should(HaveLen(2), "ready CoreDNS pods, by node")
	}, SpecTimeout(6*time.Minute))
})

// The API's VIP moves: with the node holding it shut down, the API still answers through the VIP from another node.
// Not in the mark: a node shut down and started again loads the other two VMs (etcd catching up, Ceph peering, every
// container of the node starting) enough that k3s lost its leases right after it on the testbed (2026-11-26), so it runs
// by hand with the power specs (just testbed-power), as production's ProductionVIPMoves does with hardware-proof
var _ = Describe("TestbedVIPMoves", Label("testbed", "power", "vip-moves"), func() {
	It("moves the API's VIP off a shut-down node", func(ctx SpecContext) {
		// The specs run in any order: on a fresh install kube-vip may not hold the lease yet
		var holder string
		Eventually(ctx, func() string {
			holder, _ = kube.Kubectl(ctx, "kube-system", "get", "lease", "plndr-cp-lock", "-o", "jsonpath={.spec.holderIdentity}")
			return holder
		}).WithTimeout(5*time.Minute).WithPolling(10*time.Second).ShouldNot(BeEmpty(), "no kube-vip leader for the control plane")
		bootID := func(ctx context.Context) string {
			id, _ := kube.Kubectl(ctx, "", "get", "node", holder, "-o", "jsonpath={.status.nodeInfo.bootID}")
			return id
		}
		booted := bootID(ctx)
		GinkgoWriter.Printf("%s holds the VIP: shutting it down\n", holder)
		virsh(ctx, "shutdown", holder)
		DeferCleanup(func(ctx SpecContext) {
			Eventually(ctx, func() string { return domstate(ctx, holder) }).WithTimeout(3 * time.Minute).WithPolling(5 * time.Second).Should(Equal("shut off"))
			virsh(ctx, "start", holder)
			// The API server reports the node's last status until its kubelet reports again: wait for the new boot
			Eventually(ctx, func() bool { id := bootID(ctx); return id != "" && id != booted }).
				WithTimeout(10*time.Minute).WithPolling(10*time.Second).Should(BeTrue(), "%s did not come back", holder)
			waitNodeReady(ctx, holder, 10*time.Minute)
		}, NodeTimeout(25*time.Minute))
		Eventually(ctx, func() string { return domstate(ctx, holder) }).WithTimeout(3*time.Minute).WithPolling(5*time.Second).
			Should(Equal("shut off"), "%s did not shut down", holder)
		start := time.Now()
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, "", "get", "--raw", "/readyz")
			return out
		}).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(Equal("ok"), "the API did not answer through the VIP without %s", holder)
		GinkgoWriter.Printf("the API answered through the VIP %s after %s's shutdown\n", time.Since(start).Round(time.Second), holder)
		next, err := kube.Kubectl(ctx, "kube-system", "get", "lease", "plndr-cp-lock", "-o", "jsonpath={.spec.holderIdentity}")
		Expect(err).NotTo(HaveOccurred())
		Expect(next).NotTo(Equal(holder), "the VIP did not move")
	}, SpecTimeout(20*time.Minute))
})

// Ceph on three nodes: healthy, an OSD on each node, and a volume written on one node read back from another
var _ = Describe("TestbedCeph", Label("testbed", "production", "proof"), func() {
	It("serves a volume across nodes", func(ctx SpecContext) {
		Eventually(ctx, func() string {
			health, _ := kube.Kubectl(ctx, "rook-ceph", "get", "cephcluster", "-o", "jsonpath={.items[*].status.ceph.health}")
			return health
		}).WithTimeout(30*time.Minute).WithPolling(15*time.Second).Should(Equal("HEALTH_OK"), "Ceph is not HEALTH_OK")
		names, _ := metalHosts()
		// HEALTH_OK can come while Rook still recreates an OSD's pod
		var osds string
		Eventually(ctx, func() bool {
			osds, _ = kube.Kubectl(ctx, "rook-ceph", "get", "pods", "-l", "app=rook-ceph-osd",
				"-o", `jsonpath={range .items[*]}{.spec.nodeName}{" "}{.status.phase}{"\n"}{end}`)
			for _, name := range names {
				if !strings.Contains(osds, name+" Running") {
					return false
				}
			}
			return true
		}).WithTimeout(10*time.Minute).WithPolling(15*time.Second).Should(BeTrue(), func() string {
			return "an OSD is not running:\n" + osds
		})

		ns := fmt.Sprintf("testbed-ceph-%d", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, ns)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, ns)).To(Succeed()) }, NodeTimeout(5*time.Minute))
		pod := func(name, node, command string) string {
			return fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":%q},"spec":{"nodeName":%q,"restartPolicy":"Never",
			"securityContext":{"runAsNonRoot":true,"runAsUser":65534,"fsGroup":65534,"seccompProfile":{"type":"RuntimeDefault"}},
			"containers":[{"name":"c","image":"docker.io/library/busybox:1.37.0","command":["sh","-c",%q],"volumeMounts":[{"name":"v","mountPath":"/data"}],
			"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}],
			"volumes":[{"name":"v","persistentVolumeClaim":{"claimName":"data"}}]}}`, name, node, command)
		}
		claim := `{"apiVersion":"v1","kind":"PersistentVolumeClaim","metadata":{"name":"data"},
		"spec":{"accessModes":["ReadWriteOnce"],"storageClassName":"standard-rwo","resources":{"requests":{"storage":"1Gi"}}}}`
		Expect(kube.Apply(ctx, ns, claim)).To(Succeed())
		Expect(kube.Apply(ctx, ns, pod("writer", names[0], "echo testbed-ceph > /data/probe && sync"))).To(Succeed())
		waitPodSucceeded(ctx, ns, "writer")
		out, err := kube.Kubectl(ctx, ns, "delete", "pod", "writer", "--wait")
		Expect(err).NotTo(HaveOccurred(), out)
		Expect(kube.Apply(ctx, ns, pod("reader", names[1], "cat /data/probe"))).To(Succeed())
		waitPodSucceeded(ctx, ns, "reader")
		logs, err := kube.Kubectl(ctx, ns, "logs", "reader")
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).To(Equal("testbed-ceph"), "written on %s, read on %s", names[0], names[1])
	}, SpecTimeout(55*time.Minute))

	// The hourly snapshots and Velero's backups take CSI snapshots of ceph-block: without the RBD driver's
	// csi-snapshotter every VolumeSnapshot stays unready, and nothing else fails (production's first day)
	It("snapshots and restores a volume", func(ctx SpecContext) {
		ns := fmt.Sprintf("testbed-snapshot-%d", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, ns)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, ns)).To(Succeed()) }, NodeTimeout(5*time.Minute))
		pod := func(name, claim, command string) string {
			return fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":%q},"spec":{"restartPolicy":"Never",
			"securityContext":{"runAsNonRoot":true,"runAsUser":65534,"fsGroup":65534,"seccompProfile":{"type":"RuntimeDefault"}},
			"containers":[{"name":"c","image":"docker.io/library/busybox:1.37.0","command":["sh","-c",%q],"volumeMounts":[{"name":"v","mountPath":"/data"}],
			"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}],
			"volumes":[{"name":"v","persistentVolumeClaim":{"claimName":%q}}]}}`, name, command, claim)
		}
		Expect(kube.Apply(ctx, ns, `{"apiVersion":"v1","kind":"PersistentVolumeClaim","metadata":{"name":"data"},
		"spec":{"accessModes":["ReadWriteOnce"],"storageClassName":"standard-rwo","resources":{"requests":{"storage":"1Gi"}}}}`)).To(Succeed())
		Expect(kube.Apply(ctx, ns, pod("writer", "data", "echo testbed-snapshot > /data/probe && sync"))).To(Succeed())
		waitPodSucceeded(ctx, ns, "writer")
		out, err := kube.Kubectl(ctx, ns, "delete", "pod", "writer", "--wait")
		Expect(err).NotTo(HaveOccurred(), out)

		Expect(kube.Apply(ctx, ns, `{"apiVersion":"snapshot.storage.k8s.io/v1","kind":"VolumeSnapshot","metadata":{"name":"data"},
		"spec":{"volumeSnapshotClassName":"ceph-block","source":{"persistentVolumeClaimName":"data"}}}`)).To(Succeed())
		var status string
		Eventually(ctx, func() string {
			status, _ = kube.Kubectl(ctx, ns, "get", "volumesnapshot", "data", "-o", "jsonpath={.status}")
			ready, _ := kube.Kubectl(ctx, ns, "get", "volumesnapshot", "data", "-o", "jsonpath={.status.readyToUse}")
			return ready
		}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(Equal("true"), func() string {
			return "the snapshot is not ready: " + status
		})

		Expect(kube.Apply(ctx, ns, `{"apiVersion":"v1","kind":"PersistentVolumeClaim","metadata":{"name":"restored"},
		"spec":{"accessModes":["ReadWriteOnce"],"storageClassName":"standard-rwo","resources":{"requests":{"storage":"1Gi"}},
		"dataSource":{"apiGroup":"snapshot.storage.k8s.io","kind":"VolumeSnapshot","name":"data"}}}`)).To(Succeed())
		Expect(kube.Apply(ctx, ns, pod("reader", "restored", "cat /data/probe"))).To(Succeed())
		waitPodSucceeded(ctx, ns, "reader")
		logs, err := kube.Kubectl(ctx, ns, "logs", "reader")
		Expect(err).NotTo(HaveOccurred())
		Expect(logs).To(Equal("testbed-snapshot"))
	}, SpecTimeout(15*time.Minute))

	// lab backup restore makes an app's volume a clone, and the hourly snapshot after it made ceph-csi flatten the
	// clone's parent while the kernel had the clone mapped: from then on it read zeros without an error, and the next
	// writes made them permanent (production's Kanidm, 2026-12-27; ceph/ceph-csi#6839). system/rook-ceph's clone depth
	// limits prevent the flatten
	It("keeps a restored volume's data through its next snapshot", func(ctx SpecContext) {
		ns := fmt.Sprintf("testbed-clone-%d", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, ns)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, ns)).To(Succeed()) }, NodeTimeout(5*time.Minute))
		run := func(name, claim, command string) {
			GinkgoHelper()
			Expect(kube.Apply(ctx, ns, fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":%q},"spec":{"restartPolicy":"Never",
			"terminationGracePeriodSeconds":1,
			"securityContext":{"runAsNonRoot":true,"runAsUser":65534,"fsGroup":65534,"seccompProfile":{"type":"RuntimeDefault"}},
			"containers":[{"name":"c","image":"docker.io/library/busybox:1.37.0","command":["sh","-c",%q],"volumeMounts":[{"name":"v","mountPath":"/data"}],
			"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}],
			"volumes":[{"name":"v","persistentVolumeClaim":{"claimName":%q}}]}}`, name, command, claim))).To(Succeed())
		}
		volume := func(name, source string) {
			GinkgoHelper()
			Expect(kube.Apply(ctx, ns, fmt.Sprintf(`{"apiVersion":"v1","kind":"PersistentVolumeClaim","metadata":{"name":%q},
			"spec":{"accessModes":["ReadWriteOnce"],"storageClassName":"standard-rwo","resources":{"requests":{"storage":"1Gi"}}%s}}`, name, source))).To(Succeed())
		}
		snapshot := func(name, claim string) {
			GinkgoHelper()
			Expect(kube.Apply(ctx, ns, fmt.Sprintf(`{"apiVersion":"snapshot.storage.k8s.io/v1","kind":"VolumeSnapshot","metadata":{"name":%q},
			"spec":{"volumeSnapshotClassName":"ceph-block","source":{"persistentVolumeClaimName":%q}}}`, name, claim))).To(Succeed())
			Eventually(ctx, func() string {
				ready, _ := kube.Kubectl(ctx, ns, "get", "volumesnapshot", name, "-o", "jsonpath={.status.readyToUse}")
				return ready
			}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(Equal("true"), "snapshot %s is not ready", name)
		}
		deleted := func(kind, name string) {
			GinkgoHelper()
			out, err := kube.Kubectl(ctx, ns, "delete", kind, name, "--wait")
			Expect(err).NotTo(HaveOccurred(), out)
		}

		// Random data over many of the image's 4 MiB objects, its checksum kept outside the volume
		volume("data", "")
		run("writer", "data", "dd if=/dev/urandom of=/data/probe bs=1M count=200 2>/dev/null && sync && sha256sum /data/probe")
		waitPodSucceeded(ctx, ns, "writer")
		written, err := kube.Kubectl(ctx, ns, "logs", "writer")
		Expect(err).NotTo(HaveOccurred())
		Expect(written).To(HaveSuffix("/data/probe"))
		deleted("pod", "writer")
		snapshot("before", "data")
		deleted("pvc", "data")

		// The app runs on the restored volume, nothing of the file read yet, when the next snapshot is taken
		volume("restored", `,"dataSource":{"apiGroup":"snapshot.storage.k8s.io","kind":"VolumeSnapshot","name":"before"}`)
		run("app", "restored", "sleep 3600")
		out, err := kube.Kubectl(ctx, ns, "wait", "--for=condition=Ready", "pod/app", "--timeout=5m")
		Expect(err).NotTo(HaveOccurred(), out)
		snapshot("after", "restored")
		// The reads go wrong once the parent is flattened and the deleted volume's image is purged from Ceph's trash, which
		// the manager retries after 30 s, then 60, 90 and so on up to 300: read past the retry at about 450 s. Direct
		// reads only: a cached one, taken while the data was still right, would answer every later read
		sum := strings.Fields(written)[0]
		for end := time.Now().Add(9 * time.Minute); time.Now().Before(end); sleep(ctx, 20*time.Second) {
			read, err := kube.Kubectl(ctx, ns, "exec", "app", "--", "sh", "-c", "set -o pipefail; dd if=/data/probe iflag=direct bs=4M 2>/dev/null | sha256sum")
			Expect(err).NotTo(HaveOccurred(), read)
			Expect(strings.Fields(read)[0]).To(Equal(sum), "the restored volume reads other data after its next snapshot")
		}
	}, SpecTimeout(35*time.Minute))
})

func waitPodSucceeded(ctx context.Context, namespace, name string) {
	GinkgoHelper()
	var phase string
	Eventually(ctx, func() bool {
		phase, _ = kube.Kubectl(ctx, namespace, "get", "pod", name, "-o", "jsonpath={.status.phase}")
		return phase == "Succeeded" || phase == "Failed"
	}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "pod %s did not finish", name)
	Expect(phase).To(Equal("Succeeded"), "pod %s failed", name)
}

// A Gateway pod restarting changes its EndpointSlice: k3s's ServiceLB, which ignores loadBalancerClass, then wrote the
// Service's status empty. When that came after kube-vip's own write, nothing wrote it again and kube-proxy had no rule
// for the VIP, for good. The two race, so the spec reads every second: the empty status itself is the failure,
// whichever came last
var _ = Describe("TestbedGatewayKeepsItsAddress", Label("testbed", "proof"), func() {
	It("keeps the Gateway's address while its pod restarts", func(ctx SpecContext) {
		Eventually(ctx, func() bool { return gatewayAnswers(ctx) }).WithTimeout(30*time.Minute).WithPolling(10*time.Second).
			Should(BeTrue(), "the Gateway's VIP does not answer")
		pods, err := kube.Kubectl(ctx, "istio-system", "get", "pods", "-l", "gateway.networking.k8s.io/gateway-name=gateway", "-o", "name")
		Expect(err).NotTo(HaveOccurred())
		out, err := kube.Kubectl(ctx, "istio-system", "delete", strings.Fields(pods)[0], "--wait=false")
		Expect(err).NotTo(HaveOccurred(), out)
		// Long enough for the pod to return and for what its endpoints set off
		deadline := time.Now().Add(3 * time.Minute)
		for time.Now().Before(deadline) {
			status, err := kube.Kubectl(ctx, "istio-system", "get", "service", "gateway-istio", "-o", "jsonpath={.status.loadBalancer.ingress[*].ip}")
			// The API may be busy: only an answer counts
			if err == nil {
				Expect(status).NotTo(BeEmpty(), "the Service's address went away with its pod")
			}
			sleep(ctx, time.Second)
		}
		Eventually(ctx, func() bool {
			out, err := kube.Kubectl(ctx, "istio-system", "get", "deployment", "gateway-istio", "-o", "jsonpath={.status.readyReplicas}")
			return err == nil && out != "" && out != "0"
		}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "the Gateway's pod did not return")
		Eventually(ctx, func() bool { return gatewayAnswers(ctx) }).WithTimeout(2*time.Minute).WithPolling(5*time.Second).
			Should(BeTrue(), "the Gateway's VIP stopped answering")
	}, SpecTimeout(45*time.Minute))
})

// Layer 2: pods on two nodes reach each other through ztunnel, the mesh refuses what no policy allows, and the Gateway
// answers at its VIP with a certificate from the local CA
var _ = Describe("TestbedMesh", Label("testbed", "proof"), func() {
	It("carries the mesh across nodes", func(ctx SpecContext) {
		testbedMeshWorks(ctx)
	}, SpecTimeout(60*time.Minute))
})

func testbedMeshWorks(ctx context.Context) {
	GinkgoHelper()
	// Not its status: Programmed stays False after its only pod's node goes, until istiod restarts, though it serves again
	Eventually(ctx, func() bool { return gatewayAnswers(ctx) }).WithTimeout(30*time.Minute).WithPolling(10*time.Second).
		Should(BeTrue(), "the Gateway does not answer")

	names, _ := metalHosts()
	suffix := time.Now().Unix()
	meshed := fmt.Sprintf("testbed-mesh-%d", suffix)
	stranger := fmt.Sprintf("testbed-stranger-%d", suffix)
	outside := fmt.Sprintf("testbed-outside-%d", suffix)
	for _, ns := range []struct{ name, mode string }{{meshed, "ambient"}, {stranger, "ambient"}, {outside, "none"}} {
		Expect(kube.Apply(ctx, "", fmt.Sprintf(`{"apiVersion":"v1","kind":"Namespace","metadata":{"name":%q,"labels":{"istio.io/dataplane-mode":%q}}}`, ns.name, ns.mode))).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, ns.name)).To(Succeed()) }, NodeTimeout(5*time.Minute))
	}
	Expect(kube.Apply(ctx, meshed, fmt.Sprintf(`{"apiVersion":"security.istio.io/v1","kind":"AuthorizationPolicy","metadata":{"name":"allow","namespace":%q},
		"spec":{"action":"ALLOW","rules":[{"from":[{"source":{"namespaces":[%q]}}]}]}}`, meshed, meshed))).To(Succeed())
	Expect(kube.Apply(ctx, meshed, fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":"server"},"spec":{"nodeName":%q,
		"containers":[{"name":"c","image":"busybox:1.37.0","command":["sh","-c","mkdir -p /www && echo ok > /www/index.html && exec httpd -f -p 8080 -h /www"]}]}}`, names[0]))).To(Succeed())
	// As terratest's WaitUntilPodAvailable: 40 tries 15 s apart
	Eventually(ctx, func() string {
		out, _ := kube.Kubectl(ctx, meshed, "get", "pod", "server", "-o", `jsonpath={.status.conditions[?(@.type=="Ready")].status}`)
		return out
	}).WithTimeout(10*time.Minute).WithPolling(15*time.Second).Should(Equal("True"), "the server pod is not ready")
	redirection, err := kube.Kubectl(ctx, meshed, "get", "pod", "server", "-o", `jsonpath={.metadata.annotations.ambient\.istio\.io/redirection}`)
	Expect(err).NotTo(HaveOccurred())
	Expect(redirection).To(Equal("enabled"), "the server is not redirected to ztunnel")
	ip, err := kube.Kubectl(ctx, meshed, "get", "pod", "server", "-o", "jsonpath={.status.podIP}")
	Expect(err).NotTo(HaveOccurred())

	// From another node, so the connection crosses between two ztunnels
	curl := func(namespace, name string) string {
		Expect(kube.Apply(ctx, namespace, fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":%q},"spec":{"nodeName":%q,"restartPolicy":"Never",
			"containers":[{"name":"c","image":"curlimages/curl:8.23.0","command":["sh","-c",%q]}]}}`, name, names[1],
			fmt.Sprintf(`sleep 5; curl -s -m 10 -o /dev/null -w "%%{http_code}" http://%s:8080/ || true`, ip)))).To(Succeed())
		waitPodSucceeded(ctx, namespace, name)
		out, err := kube.Kubectl(ctx, namespace, "logs", name)
		Expect(err).NotTo(HaveOccurred())
		return strings.TrimSpace(out)
	}
	since := time.Now().UTC().Format(time.RFC3339)
	Expect(curl(meshed, "neighbour")).To(Equal("200"), "a meshed pod on another node, in the allowed namespace")
	Expect(curl(stranger, "stranger")).To(Equal("000"), "a meshed pod no policy allows")
	Expect(curl(outside, "plaintext")).To(Equal("000"), "a pod outside the mesh, in plaintext")
	logs := ztunnelLogsSince(ctx, since)
	source := func(namespace string) string {
		return fmt.Sprintf(`src.identity="spiffe://cluster.local/ns/%s/sa/default"`, namespace)
	}
	Expect(logs).To(ContainSubstring(source(meshed)), "ztunnel did not carry the neighbour's identity")
	Expect(logs).To(MatchRegexp(regexp.QuoteMeta(source(stranger))+`[^\n]*policy rejection|policy rejection[^\n]*`+regexp.QuoteMeta(source(stranger))),
		"ztunnel did not refuse the stranger by policy")

	vip, err := testbedGatewayVIP()
	Expect(err).NotTo(HaveOccurred())
	host := "probe." + suiteDomain
	var answer, issuer []byte
	Eventually(ctx, func() bool {
		answer, err = groupCommand(ctx, "curl", "-sk", "-m", "10", "-o", "/dev/null", "-w", "%{http_code}", "--resolve", host+":80:"+vip, "http://"+host+"/").CombinedOutput()
		return err == nil && string(answer) == "301"
	}).WithTimeout(10*time.Minute).WithPolling(10*time.Second).Should(BeTrue(), func() string {
		return fmt.Sprintf("port 80 at the VIP: %s", answer)
	})
	Eventually(ctx, func() bool {
		issuer, err = groupCommand(ctx, "sh", "-c", fmt.Sprintf(`curl -skv -m 10 -o /dev/null --resolve %s:443:%s https://%s/ 2>&1 | grep -i 'issuer:'`, host, vip, host)).CombinedOutput()
		return err == nil && strings.Contains(string(issuer), "homelab-dev-ca")
	}).WithTimeout(10*time.Minute).WithPolling(10*time.Second).Should(BeTrue(), func() string {
		return fmt.Sprintf("the certificate at the VIP: %s", issuer)
	})
}

// applyTestbedPostgres creates a namespace in the mesh holding CloudNativePG's Cluster db, three instances on Ceph, and
// returns the namespace; it is deleted when the spec ends
func applyTestbedPostgres(ctx context.Context) string {
	GinkgoHelper()
	out, err := groupCommand(ctx, "yq", ".database.cnpg.image", filepath.Join(repo.Root(), "platform/forgejo/values.yaml")).Output()
	Expect(err).NotTo(HaveOccurred())
	image := strings.TrimSpace(string(out))
	ns := fmt.Sprintf("testbed-postgres-%d", time.Now().Unix())
	Expect(kube.Apply(ctx, "", fmt.Sprintf(`{"apiVersion":"v1","kind":"Namespace","metadata":{"name":%q,"labels":{"istio.io/dataplane-mode":"ambient"}}}`, ns))).To(Succeed())
	DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, ns)).To(Succeed()) }, NodeTimeout(5*time.Minute))
	Expect(kube.Apply(ctx, ns, fmt.Sprintf(`{"apiVersion":"v1","kind":"List","items":[
		{"apiVersion":"security.istio.io/v1","kind":"AuthorizationPolicy","metadata":{"name":"allow","namespace":%[1]q},
			"spec":{"action":"ALLOW","rules":[{"from":[{"source":{"namespaces":[%[1]q]}}]}]}},
		{"apiVersion":"security.istio.io/v1","kind":"AuthorizationPolicy","metadata":{"name":"allow-cnpg-status","namespace":%[1]q},
			"spec":{"action":"ALLOW","selector":{"matchLabels":{"cnpg.io/cluster":"db"}},"rules":[{"to":[{"operation":{"ports":["8000"]}}]}]}},
		{"apiVersion":"security.istio.io/v1","kind":"PeerAuthentication","metadata":{"name":"db-status","namespace":%[1]q},
			"spec":{"selector":{"matchLabels":{"cnpg.io/cluster":"db"}},"mtls":{"mode":"STRICT"},"portLevelMtls":{"8000":{"mode":"PERMISSIVE"}}}}]}`, ns))).To(Succeed())
	cluster := fmt.Sprintf(`{"apiVersion":"postgresql.cnpg.io/v1","kind":"Cluster","metadata":{"name":"db","namespace":%q},
		"spec":{"instances":3,"imageName":%q,"storage":{"size":"1Gi","storageClass":"standard-rwo"}}}`, ns, image)
	// The operator's CRD and webhook may still be coming up on a fresh install
	Eventually(ctx, func() error { return kube.Apply(ctx, ns, cluster) }).WithTimeout(20*time.Minute).WithPolling(15*time.Second).
		Should(Succeed(), "CloudNativePG refuses the Cluster")
	return ns
}

// postgres reads the Cluster db's status and runs psql in its pods
type postgres struct {
	ctx       context.Context
	namespace string
}

func (p postgres) status(field string) string {
	out, _ := kube.Kubectl(p.ctx, p.namespace, "get", "cluster", "db", "-o", "jsonpath={.status."+field+"}")
	return out
}

func (p postgres) psql(pod, query string) (string, error) {
	out, err := kube.Kubectl(p.ctx, p.namespace, "exec", pod, "-c", "postgres", "--", "psql", "-d", "app", "-tAc", query)
	return strings.TrimSpace(out), err
}

// Three CloudNativePG instances across the nodes, in the mesh and on Ceph as Forgejo's database is in production
// (platform/forgejo/templates/database.yaml): the primary's pod goes, a replica on another node takes over and keeps the
// data. This workstation does not hold that layer (docs/how-to/install/testbed.md): it runs where the list names the
// operator
var _ = Describe("TestbedPostgresFailover", Label("testbed", "proof"), func() {
	It("fails over and keeps the data", func(ctx SpecContext) {
		if !strings.Contains(strings.Join(testbedList(ctx), " "), "platform/cloudnative-pg") {
			Skip("system/argocd/values-testbed.yaml does not list platform/cloudnative-pg")
		}
		db := postgres{ctx, applyTestbedPostgres(ctx)}
		allReady := func(message string) {
			Eventually(ctx, func() string { return db.status("readyInstances") }).WithTimeout(30*time.Minute).WithPolling(10*time.Second).
				Should(Equal("3"), message)
		}
		node := func(pod string) string {
			out, err := kube.Kubectl(ctx, db.namespace, "get", "pod", pod, "-o", "jsonpath={.spec.nodeName}")
			Expect(err).NotTo(HaveOccurred())
			return out
		}
		allReady("three instances are not ready")
		primary := db.status("currentPrimary")
		Expect(primary).NotTo(BeEmpty())
		_, err := db.psql(primary, "CREATE TABLE probe (value text); INSERT INTO probe VALUES ('testbed-postgres')")
		Expect(err).NotTo(HaveOccurred())
		pods, err := kube.Kubectl(ctx, db.namespace, "get", "pods", "-l", "cnpg.io/cluster=db,cnpg.io/instanceRole=replica", "-o", "jsonpath={.items[*].metadata.name}")
		Expect(err).NotTo(HaveOccurred())
		replicas := strings.Fields(pods)
		Expect(replicas).To(HaveLen(2))
		// Replication is asynchronous: only a row the replicas hold must survive
		for _, replica := range replicas {
			Eventually(ctx, func() bool {
				value, err := db.psql(replica, "SELECT value FROM probe")
				return err == nil && value == "testbed-postgres"
			}).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "%s did not receive the row", replica)
		}

		lost := node(primary)
		out, err := kube.Kubectl(ctx, db.namespace, "delete", "pod", primary, "--wait=false")
		Expect(err).NotTo(HaveOccurred(), out)
		Eventually(ctx, func() bool {
			current := db.status("currentPrimary")
			return current != "" && current != primary && db.status("targetPrimary") == current
		}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "no replica was promoted")
		promoted := db.status("currentPrimary")
		Expect(node(promoted)).NotTo(Equal(lost), "the new primary is on the node that lost the old one")
		Eventually(ctx, func() bool {
			value, err := db.psql(promoted, "INSERT INTO probe VALUES ('after'); SELECT value FROM probe WHERE value = 'testbed-postgres'")
			return err == nil && strings.HasSuffix(value, "testbed-postgres")
		}).WithTimeout(3*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "the promoted %s neither keeps the row nor takes writes", promoted)
		// The old primary comes back as a replica of the new one
		allReady("the old primary did not come back")
		Eventually(ctx, func() bool {
			value, err := db.psql(primary, "SELECT count(*) FROM probe")
			return err == nil && value == "2"
		}).WithTimeout(5*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "%s did not catch up", primary)
	}, SpecTimeout(60*time.Minute))
})

// Step 15h on NixOS's kernel: every node runs the kubelet with seccomp-default and holds Buildah's Localhost profile,
// a pod naming no profile cannot unshare, and Buildah builds under its profile (the golden path does not run here)
var _ = Describe("TestbedSeccomp", Label("testbed", "production", "proof"), func() {
	It("runs pods under RuntimeDefault and Buildah under its profile", func(ctx SpecContext) {
		want, err := os.ReadFile(filepath.Join(repo.Root(), "infra", "_modules", "metal", "flake", "seccomp", "buildah.json"))
		Expect(err).NotTo(HaveOccurred())
		names, ips := metalHosts()
		for _, name := range names {
			profile, err := testbedSSH(ctx, ips[name], "cat /var/lib/kubelet/seccomp/homelab/buildah.json")
			Expect(err).NotTo(HaveOccurred(), "%s: %s", name, profile)
			Expect(profile).To(Equal(strings.TrimSpace(string(want))), "%s holds another profile", name)
			unit, err := testbedSSH(ctx, ips[name], "systemctl cat k3s")
			Expect(err).NotTo(HaveOccurred(), unit)
			Expect(unit).To(ContainSubstring("--kubelet-arg=seccomp-default=true"), name)
		}

		namespace := fmt.Sprintf("seccomp-test-%d", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { _ = kube.DeleteNamespace(ctx, namespace) }, NodeTimeout(5*time.Minute))
		// Its probes run as root in a user namespace (Buildah's steps): on production, where Kyverno refuses, an
		// exception from the admin kubeconfig (the testbed runs no Kyverno, so the kind is absent there)
		if suiteEnv() == "production" {
			// restrict-seccomp-strict too: the first probe names no profile on purpose, to see the kubelet's default
			adminException(ctx, namespace, "seccomp-probes", nil, append(rootPolicies, "disallow-privilege-escalation", "disallow-capabilities-strict", "restrict-seccomp-strict")...)
		}
		run := func(name, image, profile, command string) (string, string) {
			GinkgoHelper()
			security := ""
			if profile != "" {
				security = fmt.Sprintf(`"securityContext":{"seccompProfile":{"type":"Localhost","localhostProfile":%q}},`, profile)
			}
			Expect(kube.Apply(ctx, namespace, fmt.Sprintf(`{"apiVersion":"v1","kind":"Pod","metadata":{"name":%q},"spec":{%s
				"restartPolicy":"Never","hostUsers":false,"containers":[{"name":"c","image":%q,"command":["sh","-c",%q]}]}}`,
				name, security, image, command))).To(Succeed())
			var phase string
			Eventually(ctx, func() string {
				phase, _ = kube.Kubectl(ctx, namespace, "get", "pod", name, "-o", "jsonpath={.status.phase}")
				return phase
			}).WithTimeout(10*time.Minute).WithPolling(5*time.Second).Should(Or(Equal("Succeeded"), Equal("Failed")), name)
			logs, _ := kube.Kubectl(ctx, namespace, "logs", name)
			return phase, logs
		}

		_, logs := run("runtime-default", "docker.io/library/busybox:1.37.0", "", "grep Seccomp: /proc/self/status; unshare -U true && echo UNSHARED")
		Expect(logs).To(MatchRegexp(`Seccomp:\s+2`), "a pod naming no profile runs unconfined")
		Expect(logs).NotTo(ContainSubstring("UNSHARED"))

		phase, logs := run("buildah", "quay.io/buildah/stable:v1.43.5", "homelab/buildah.json", `set -e; mkdir /w; cd /w
printf 'FROM docker.io/library/busybox:1.37.0\nRUN echo probe > /probe.txt\n' > Containerfile
buildah --storage-driver vfs build --isolation chroot -t probe . && echo BUILT`)
		Expect(phase).To(Equal("Succeeded"), logs)
		Expect(logs).To(ContainSubstring("BUILT"))
	}, SpecTimeout(20*time.Minute))
})

// etcdHealthyMembers is how many of etcd's members answer healthy, asked from the node at ip (etcdctl on the node)
func etcdHealthyMembers(ctx context.Context, ip string) int {
	tls := "/var/lib/rancher/k3s/server/tls/etcd"
	out, _ := testbedSSH(ctx, ip, fmt.Sprintf("etcdctl --endpoints https://127.0.0.1:2379 --cacert %[1]s/server-ca.crt --cert %[1]s/server-client.crt --key %[1]s/server-client.key endpoint health --cluster 2>&1", tls))
	return strings.Count(out, "is healthy")
}
