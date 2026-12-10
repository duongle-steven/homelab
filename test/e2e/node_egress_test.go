package e2e

import (
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	"github.com/duongle-steven/homelab/test/internal/repo"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The namespace of NodeEgressFamily's throwaway pods: Argo CD does not manage it, so no egress policy holds them and
// only the nodes' rule stands between them and the family network
const nodeEgressNamespace = "node-egress-test"

// blockedEgress reads config.json's network.blocked_egress for the environment under test
func blockedEgress() []string {
	GinkgoHelper()
	raw, err := os.ReadFile(filepath.Join(repo.Root(), "infra", metalEnv(), "cluster", "config.json"))
	Expect(err).NotTo(HaveOccurred())
	var config struct {
		Network struct {
			BlockedEgress []string `json:"blocked_egress"`
		} `json:"network"`
	}
	Expect(json.Unmarshal(raw, &config)).To(Succeed())
	return config.Network.BlockedEgress
}

// probeCommand connects to the probe on port and prints curl's exit status ("exit=N"): a shell command for the node (ssh)
// and the pod (kubectl exec), which return its output whatever curl did
func probeCommand(probe, port string) string {
	return "curl -s --connect-timeout 5 -o /dev/null http://" + net.JoinHostPort(probe, port) + "/; echo exit=$?"
}

// probeDropped reports whether the probe timed out connecting (curl's 28), which a DROP produces: a refusal (7), no
// route or an answer means the packet reached somewhere
func probeDropped(out string) bool { return strings.Contains(out, "exit=28") }

// NodeEgressFamily (G5, docs/superpowers/specs/2026-12-02-family-egress-design.md): the nodes and the pods they forward
// reach nothing on the family network, the first address of the first blocked range (the ISP modem), while the
// workstation, on the router's LAN but no node, still reaches it and the nodes still reach the internet
var _ = Describe("NodeEgressFamily", Label("production", "proof"), Ordered, ContinueOnFailure, func() {
	var names []string
	var ips map[string]string
	var cidrs []string
	var probe, port string
	BeforeAll(func() {
		cidrs = blockedEgress()
		if len(cidrs) == 0 {
			Skip("config.json names no network.blocked_egress")
		}
		prefix, err := netip.ParsePrefix(cidrs[0])
		Expect(err).NotTo(HaveOccurred())
		probe = prefix.Masked().Addr().Next().String()
		names, ips = metalHosts()
	})

	// The control, and the port the checks below probe: without it a probe address that answers nobody would pass them
	It("is reachable from the workstation", func(ctx SpecContext) {
		var errs []string
		for _, p := range []string{"80", "443"} {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(probe, p), 5*time.Second)
			if err == nil {
				conn.Close()
				port = p
				return
			}
			errs = append(errs, err.Error())
		}
		Fail(fmt.Sprintf("no control: the workstation cannot reach %s either: %v", probe, errs))
	}, SpecTimeout(time.Minute))

	It("is dropped from every node", func(ctx SpecContext) {
		for _, name := range names {
			Expect(port).NotTo(BeEmpty(), "no control")
			out, _ := testbedSSH(ctx, ips[name], probeCommand(probe, port))
			Expect(probeDropped(out)).To(BeTrue(), "%s reaches %s:%s: %s", name, probe, port, out)
			chain, err := testbedSSH(ctx, ips[name], "iptables -t raw -S homelab-egress")
			Expect(err).NotTo(HaveOccurred(), chain)
			for _, cidr := range cidrs {
				Expect(chain).To(ContainSubstring("-A homelab-egress -d "+cidr+" -j DROP"), name)
			}
			for _, hook := range []string{"OUTPUT", "PREROUTING"} {
				rules, err := testbedSSH(ctx, ips[name], "iptables -t raw -S "+hook)
				Expect(err).NotTo(HaveOccurred(), rules)
				Expect(strings.Count(rules, "-j homelab-egress")).To(Equal(1), "%s: jumps from %s: %s", name, hook, rules)
			}
		}
	}, SpecTimeout(5*time.Minute))

	It("still reaches the internet from every node", func(ctx SpecContext) {
		for _, name := range names {
			out, err := testbedSSH(ctx, ips[name], "curl -sI --max-time 10 -o /dev/null https://cloudflare.com")
			Expect(err).NotTo(HaveOccurred(), "%s: %s", name, out)
		}
	}, SpecTimeout(5*time.Minute))

	It("is dropped from a pod on every node", func(ctx SpecContext) {
		Expect(port).NotTo(BeEmpty(), "no control")
		Expect(kube.CreateNamespace(ctx, nodeEgressNamespace)).To(Succeed())
		// Gone before the spec ends: a just testbed right after stops at testbed-leftovers on a namespace still
		// terminating (the G2 testbed proof)
		DeferCleanup(func(ctx SpecContext) {
			_ = kube.DeleteNamespace(ctx, nodeEgressNamespace)
			_ = kube.WaitNamespaceGone(ctx, nodeEgressNamespace)
		}, NodeTimeout(11*time.Minute))
		for _, name := range names {
			Expect(kube.Apply(ctx, nodeEgressNamespace, fmt.Sprintf(`apiVersion: v1
kind: Pod
metadata: {name: egress-%[1]s}
spec:
  nodeName: %[1]s
  restartPolicy: Never
  securityContext: {runAsNonRoot: true, runAsUser: 65532, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: curl
      image: docker.io/curlimages/curl:8.23.0
      command: [sh, -c, 'sleep 3600']
      securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
`, name))).To(Succeed())
		}
		for _, name := range names {
			pod := "egress-" + name
			out, err := kube.Kubectl(ctx, nodeEgressNamespace, "wait", "--for=condition=Ready", "pod/"+pod, "--timeout=5m")
			Expect(err).NotTo(HaveOccurred(), out)
			// The pod has egress at all, so the drop below is the rule's
			out, err = kube.Kubectl(ctx, nodeEgressNamespace, "exec", pod, "--", "curl", "-sI", "--max-time", "10", "-o", "/dev/null", "https://cloudflare.com")
			Expect(err).NotTo(HaveOccurred(), "%s's pod to the internet: %s", name, out)
			out, _ = kube.Kubectl(ctx, nodeEgressNamespace, "exec", pod, "--", "sh", "-c", probeCommand(probe, port))
			Expect(probeDropped(out)).To(BeTrue(), "%s's pod reaches %s:%s: %s", name, probe, port, out)
		}
	}, SpecTimeout(15*time.Minute))
})
