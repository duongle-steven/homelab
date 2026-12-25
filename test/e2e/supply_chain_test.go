package e2e

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/duongle-steven/homelab/test/internal/kube"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// cosign runs the cosign CLI with the given environment; secrets go on stdin, never in arguments
func cosign(ctx context.Context, env []string, stdin string, args ...string) string {
	GinkgoHelper()
	cmd := groupCommand(ctx, "cosign", args...)
	// cosign resolves the environment's hosts to 127.0.0.1, where only the workstation's localhost proxy listens (not
	// GitHub Actions'): it goes through gatewayProxy, which dials them like the specs' own clients
	proxy := "http://" + gatewayProxy()
	cmd.Env = append(append(os.Environ(), env...), "HTTPS_PROXY="+proxy, "HTTP_PROXY="+proxy, "NO_PROXY=")
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	Expect(err).NotTo(HaveOccurred(), "cosign %s:\n%s", args[0], out)
	return string(out)
}

// gatewayProxy is an HTTP CONNECT proxy on a local port for the suite's external tools: it sends the environment's
// hosts to the Gateway through dialGateway, and other hosts as they are
var gatewayProxy = sync.OnceValue(func() string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	Expect(err).NotTo(HaveOccurred())
	go func() {
		_ = http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodConnect {
				http.Error(w, "CONNECT only", http.StatusMethodNotAllowed)
				return
			}
			upstream, err := dialGateway(r.Context(), "tcp", r.Host)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			client, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				upstream.Close()
				return
			}
			_, _ = client.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
			go func() { _, _ = io.Copy(upstream, client); upstream.Close() }()
			_, _ = io.Copy(client, upstream)
			client.Close()
		}))
	}()
	return listener.Addr().String()
})

// In the sandbox: Kyverno's image verification passes a pod whose image is signed by the policy's key and fails one
// whose image is not (the production policy's keyless identity cannot sign here: TestLabImagePolicy checks it)
var _ = Describe("SupplyChain", Label("sandbox", "testbed", "supply-chain"), func() {
	It("passes a signed image and fails an unsigned one", func(ctx SpecContext) {
		dir := GinkgoT().TempDir()
		password := generatedValue(ctx, "zot/generated/ci", "password")
		env := []string{"DOCKER_CONFIG=" + dir, "COSIGN_PASSWORD=" + fmt.Sprint(time.Now().UnixNano())}
		// The sandbox CA signs the registry's certificate: --allow-insecure-registry skips verifying it
		cosign(ctx, env, password, "login", registryHost, "-u", "ci", "--password-stdin")
		repo := registryHost + "/supply-chain-test"
		signed, unsigned := repo+":signed", repo+":unsigned"
		pushEmptyImage(ctx, password, signed, "signed")
		pushEmptyImage(ctx, password, unsigned, "unsigned")
		cosign(ctx, env, "", "generate-key-pair", "--output-key-prefix", filepath.Join(dir, "cosign"))
		// No transparency log: the policy below ignores it, and a throwaway key's entry in the public Rekor made the spec
		// depend on sigstore.dev (its 500 failed release 3's sandbox)
		cosign(ctx, env, "", "sign", "--yes", "--allow-insecure-registry", "--use-signing-config=false", "--tlog-upload=false", "--key", filepath.Join(dir, "cosign.key"), signed)
		public, err := os.ReadFile(filepath.Join(dir, "cosign.pub"))
		Expect(err).NotTo(HaveOccurred())

		namespace := fmt.Sprint("supply-chain-test-", time.Now().Unix())
		Expect(kube.CreateNamespace(ctx, namespace)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { Expect(kube.DeleteNamespace(ctx, namespace)).To(Succeed()) }, NodeTimeout(5*time.Minute))

		// Kyverno reads zot with the ci account (a pull Secret in its own namespace)
		auth := base64.StdEncoding.EncodeToString([]byte("ci:" + password))
		pull := map[string]any{"apiVersion": "v1", "kind": "Secret", "type": "kubernetes.io/dockerconfigjson",
			"metadata":   map[string]any{"name": namespace, "namespace": "kyverno"},
			"stringData": map[string]string{".dockerconfigjson": fmt.Sprintf(`{"auths":{%q:{"auth":%q}}}`, registryHost, auth)}}
		policy := map[string]any{"apiVersion": "policies.kyverno.io/v1", "kind": "ImageValidatingPolicy",
			"metadata": map[string]any{"name": namespace},
			"spec": map[string]any{
				"validationActions": []string{"Audit"},
				// Kubernetes' maximum, as the signed-image policies (system/kyverno): a verification past the default 10 s
				// failed the unsigned pod's admission on GitHub's runner (#239's sandbox, 2026-12-16)
				"webhookConfiguration": map[string]int{"timeoutSeconds": 30},
				"matchConstraints": map[string]any{
					"namespaceSelector": map[string]any{"matchLabels": map[string]string{"kubernetes.io/metadata.name": namespace}},
					"resourceRules": []map[string]any{{"apiGroups": []string{""}, "apiVersions": []string{"v1"},
						"operations": []string{"CREATE", "UPDATE"}, "resources": []string{"pods"}}}},
				"matchImageReferences":     []map[string]string{{"glob": repo + "*"}},
				"credentials":              map[string]any{"allowInsecureRegistry": true, "secrets": []string{namespace}},
				"validationConfigurations": map[string]bool{"mutateDigest": false, "verifyDigest": false, "required": true},
				"attestors": []map[string]any{{"name": "test", "cosign": map[string]any{
					"key":   map[string]string{"data": string(public)},
					"ctlog": map[string]bool{"insecureIgnoreTlog": true, "insecureIgnoreSCT": true}}}},
				"validations": []map[string]string{{
					"expression": "images.containers.map(image, verifyImageSignatures(image, [attestors.test])).all(e, e > 0)",
					"message":    "not signed by the test key"}},
			}}
		for _, doc := range []map[string]any{pull, policy} {
			manifest, err := json.Marshal(doc)
			Expect(err).NotTo(HaveOccurred())
			Expect(kube.Apply(ctx, "kyverno", string(manifest))).To(Succeed())
		}
		// DeferCleanup runs last in first out, as the defers did
		DeferCleanup(func(ctx SpecContext) {
			_, err := kube.Kubectl(ctx, "kyverno", "delete", "secret", namespace, "--ignore-not-found")
			Expect(err).NotTo(HaveOccurred())
		}, NodeTimeout(time.Minute))
		DeferCleanup(func(ctx SpecContext) {
			_, err := kube.Kubectl(ctx, namespace, "delete", "imagevalidatingpolicies.policies.kyverno.io", namespace, "--ignore-not-found")
			Expect(err).NotTo(HaveOccurred())
		}, NodeTimeout(time.Minute))
		Eventually(ctx, func() bool {
			ready, err := kube.Kubectl(ctx, namespace, "get", "imagevalidatingpolicies.policies.kyverno.io", namespace,
				"-o", `jsonpath={.status.conditionStatus.ready}`)
			return err == nil && ready == "true"
		}).WithTimeout(2*time.Minute).WithPolling(5*time.Second).Should(BeTrue(), "the test policy is not ready")

		// The pods need not run (the node has no pull credentials): Kyverno judges them at admission
		for _, pod := range [][2]string{{"signed", signed}, {"unsigned", unsigned}} {
			out, err := kube.Kubectl(ctx, namespace, append([]string{"run", pod[0], "--image=" + pod[1], "--restart=Never"}, restrictedRun(pod[0])...)...)
			Expect(err).NotTo(HaveOccurred(), out)
		}
		result := func(pod string) string {
			out, err := kube.Kubectl(ctx, namespace, "get", "policyreports.wgpolicyk8s.io",
				"-o", `jsonpath={range .items[?(@.scope.name=="`+pod+`")]}{range .results[?(@.policy=="`+namespace+`")]}{.result} {.message}{end}{end}`)
			if err != nil {
				return ""
			}
			return out
		}
		// Kyverno keeps only fail, error and warn (the chart's reporting.allowedResults): the unsigned pod's fail shows the
		// policy ran on both pods, created together, and the signed pod passes by having none. The result comes first,
		// then Kyverno's message
		Eventually(ctx, func() bool { return result("unsigned") != "" }).WithTimeout(5*time.Minute).WithPolling(10*time.Second).
			Should(BeTrue(), "no report of the test policy for the unsigned pod")
		unsignedResult := result("unsigned")
		Expect(strings.HasPrefix(unsignedResult, "fail")).To(BeTrue(), unsignedResult)
		// The signed pod's report exists before its silence counts: 30 s with no report at all proved nothing (15e)
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, namespace, "get", "policyreports.wgpolicyk8s.io", "-o", `jsonpath={.items[?(@.scope.name=="signed")].metadata.name}`)
			return out
		}).WithTimeout(5*time.Minute).WithPolling(10*time.Second).ShouldNot(BeEmpty(), "no PolicyReport for the signed pod")
		Consistently(ctx, func() string { return result("signed") }).WithTimeout(30*time.Second).WithPolling(5*time.Second).
			Should(BeEmpty(), "the signed pod has a result")

		// Refusing: the policy's event names the pod and says "fail (blocked)", which ImageSignatureRefused reads
		// (system/loki/files/policy-rules.yaml), not the "error (blocked)" of a registry that did not answer
		out, err := kube.Kubectl(ctx, namespace, "patch", "imagevalidatingpolicies.policies.kyverno.io", namespace,
			"--type=merge", "-p", `{"spec":{"validationActions":["Deny"]}}`)
		Expect(err).NotTo(HaveOccurred(), out)
		Eventually(ctx, func() error {
			_, err := kube.Kubectl(ctx, namespace, append([]string{"run", "refused", "--image=" + unsigned, "--restart=Never", "--dry-run=server"}, restrictedRun("refused")...)...)
			return err
		}).WithTimeout(2 * time.Minute).WithPolling(5 * time.Second).Should(MatchError(ContainSubstring("not signed by the test key")))
		out, err = kube.Kubectl(ctx, namespace, append([]string{"run", "refused", "--image=" + unsigned, "--restart=Never"}, restrictedRun("refused")...)...)
		Expect(err).To(HaveOccurred(), out)
		Eventually(ctx, func() string {
			out, _ := kube.Kubectl(ctx, "", "get", "events", "-A", "--field-selector", "reason=PolicyViolation,involvedObject.name="+namespace,
				"-o", `jsonpath={range .items[*]}{.involvedObject.kind} {.message}{"\n"}{end}`)
			return out
		}).WithTimeout(3 * time.Minute).WithPolling(5 * time.Second).Should(MatchRegexp(`(?m)^ImageValidatingPolicy Pod ` + namespace + `/refused: .*fail \(blocked\)`))
	}, SpecTimeout(40*time.Minute))
})
