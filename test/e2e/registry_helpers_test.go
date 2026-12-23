package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// putRegistry sends one PUT to zot as user ci and expects it created
func putRegistry(ctx context.Context, client *http.Client, password, target, contentType string, body []byte) {
	GinkgoHelper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewReader(body))
	Expect(err).NotTo(HaveOccurred())
	req.SetBasicAuth("ci", password)
	req.Header.Set("Content-Type", contentType)
	resp, err := client.Do(req)
	Expect(err).NotTo(HaveOccurred())
	answer, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	Expect(resp.StatusCode).To(Equal(http.StatusCreated), "%s", answer)
}

// pushBlob uploads one blob to a zot repository through the Gateway, as an image push does, and returns its digest
func pushBlob(ctx context.Context, repository, password string, blob []byte) string {
	GinkgoHelper()
	client := *insecureClient
	client.Timeout = 5 * time.Minute
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(blob))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+registryHost+"/v2/"+repository+"/blobs/uploads/", nil)
	Expect(err).NotTo(HaveOccurred())
	req.SetBasicAuth("ci", password)
	resp, err := client.Do(req)
	Expect(err).NotTo(HaveOccurred())
	resp.Body.Close()
	Expect(resp.StatusCode).To(Equal(http.StatusAccepted))
	location, err := resp.Location()
	Expect(err).NotTo(HaveOccurred())
	query := location.Query()
	query.Set("digest", digest)
	location.RawQuery = query.Encode()
	putRegistry(ctx, &client, password, location.String(), "application/octet-stream", blob)
	return digest
}

// pushEmptyImage pushes an OCI image with no layers to zot, unsigned, as reference (registryHost/repository:tag): for
// the specs that only judge a signature and never run the image, so nothing comes from an outside registry (Docker Hub,
// mirror.gcr.io and Amazon's copy each refused GitHub's shared addresses). The same name always gives the same digest
func pushEmptyImage(ctx context.Context, password, reference, name string) {
	GinkgoHelper()
	path, ok := strings.CutPrefix(reference, registryHost+"/")
	Expect(ok).To(BeTrue(), reference)
	repository, tag, ok := strings.Cut(path, ":")
	Expect(ok).To(BeTrue(), reference)
	config, err := json.Marshal(map[string]any{"architecture": "amd64", "os": "linux",
		"config": map[string]any{"Labels": map[string]string{"homelab.test/name": name}},
		"rootfs": map[string]any{"type": "layers", "diff_ids": []string{}}})
	Expect(err).NotTo(HaveOccurred())
	const manifestType = "application/vnd.oci.image.manifest.v1+json"
	manifest, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": manifestType,
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json",
			"digest": pushBlob(ctx, repository, password, config), "size": len(config)},
		"layers": []any{}})
	Expect(err).NotTo(HaveOccurred())
	putRegistry(ctx, insecureClient, password, "https://"+registryHost+"/v2/"+repository+"/manifests/"+tag, manifestType, manifest)
}
