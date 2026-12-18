package offline

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	labImage         = "ghcr.io/duongle-steven/homelab-lab*"
	labImageIssuer   = "https://token.actions.githubusercontent.com"
	labImageWorkflow = "https://github.com/duongle-steven/homelab/.github/workflows/lab-image.yaml@refs/heads/master"
)

// renderKyverno renders system/kyverno for env ("" or dev) and runs a yq expression on it
func renderKyverno(t *testing.T, env, expr string) string {
	t.Helper()
	cmd := exec.Command("bash", "-o", "pipefail", "-c", `scripts/render-chart system/kyverno $1 | yq -N "$0"`, expr, env)
	cmd.Dir = repo.Root()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	return strings.TrimSpace(string(out))
}

// lab's image is signed by lab-image.yaml on master, keyless, with its SBOM attested; production's Kyverno checks
// both (refused at admission since v0.8.0 signed it); the sandbox runs lab's image built from the checkout, unsigned, so it has no such policy
// (verify-ci-images, the golden path's, runs everywhere: TestCISigningRender)
func TestLabImagePolicy(t *testing.T) {
	t.Parallel()
	policy := `select(.kind == "ImageValidatingPolicy" and .metadata.name == "verify-lab-image")`
	assert.Equal(t, "verify-ci-images\nverify-backstage-image\nverify-lab-image\nverify-tessdata-image", renderKyverno(t, "", `select(.kind == "ImageValidatingPolicy") | .metadata.name`))
	assert.Equal(t, labImage, renderKyverno(t, "", policy+` | .spec.matchImageReferences[].glob`))
	assert.Equal(t, "Deny", renderKyverno(t, "", policy+` | .spec.validationActions | join(",")`))
	identity := policy + ` | .spec.attestors[] | select(.name == "github") | .cosign.keyless.identities[0]`
	// Exactly master's run of the workflow: a regex would let a branch's run pass
	assert.Equal(t, labImageIssuer, renderKyverno(t, "", identity+` | .issuer`))
	assert.Equal(t, labImageWorkflow, renderKyverno(t, "", identity+` | .subject`))
	assert.Equal(t, "null", renderKyverno(t, "", identity+` | .subjectRegExp`))
	assert.Equal(t, "https://spdx.dev/Document", renderKyverno(t, "", policy+` | .spec.attestations[] | select(.name == "sbom") | .intoto.type`))
	validations := renderKyverno(t, "", policy+` | [.spec.validations[].expression] | join(" ")`)
	assert.Contains(t, validations, "verifyImageSignatures")
	assert.Contains(t, validations, "verifyAttestationSignatures")

	assert.Empty(t, renderKyverno(t, "dev", `select(.kind == "ImageValidatingPolicy" and .metadata.name == "verify-lab-image") | .metadata.name`))
}

// Backstage's image (platform/backstage) is built like lab's: signed keyless with its SBOM attested by
// .github/workflows/backstage-image.yaml on master, which production's Kyverno checks; the sandbox runs its own build
func TestBackstageImagePolicy(t *testing.T) {
	t.Parallel()
	policy := `select(.kind == "ImageValidatingPolicy" and .metadata.name == "verify-backstage-image")`
	assert.Equal(t, "ghcr.io/duongle-steven/homelab-backstage*", renderKyverno(t, "", policy+` | .spec.matchImageReferences[].glob`))
	assert.Equal(t, "Deny", renderKyverno(t, "", policy+` | .spec.validationActions | join(",")`))
	identity := policy + ` | .spec.attestors[] | select(.name == "github") | .cosign.keyless.identities[0]`
	assert.Equal(t, labImageIssuer, renderKyverno(t, "", identity+` | .issuer`))
	assert.Equal(t, "https://github.com/duongle-steven/homelab/.github/workflows/backstage-image.yaml@refs/heads/master", renderKyverno(t, "", identity+` | .subject`))
	assert.Equal(t, "null", renderKyverno(t, "", identity+` | .subjectRegExp`))
	validations := renderKyverno(t, "", policy+` | [.spec.validations[].expression] | join(" ")`)
	assert.Contains(t, validations, "verifyImageSignatures")
	assert.Contains(t, validations, "verifyAttestationSignatures")

	assert.Empty(t, renderKyverno(t, "dev", policy+` | .metadata.name`))
}

// Tesseract's Vietnamese model (tessdata/Dockerfile) is built like lab's, signed keyless with its SBOM attested by
// .github/workflows/tessdata-image.yaml on master; paperless mounts it as an image volume, not a container, so the
// policy reads the pod's image volumes (an extractor), or it would judge nothing
func TestTessdataImagePolicy(t *testing.T) {
	t.Parallel()
	policy := `select(.kind == "ImageValidatingPolicy" and .metadata.name == "verify-tessdata-image")`
	assert.Equal(t, "ghcr.io/duongle-steven/homelab-tessdata-vie*", renderKyverno(t, "", policy+` | .spec.matchImageReferences[].glob`))
	assert.Equal(t, "Deny", renderKyverno(t, "", policy+` | .spec.validationActions | join(",")`))
	identity := policy + ` | .spec.attestors[] | select(.name == "github") | .cosign.keyless.identities[0]`
	assert.Equal(t, "https://github.com/duongle-steven/homelab/.github/workflows/tessdata-image.yaml@refs/heads/master", renderKyverno(t, "", identity+` | .subject`))
	assert.Equal(t, "volumes", renderKyverno(t, "", policy+` | .spec.images[].name`))
	assert.Contains(t, renderKyverno(t, "", policy+` | .spec.images[].expression`), "v.image.?reference")
	validations := renderKyverno(t, "", policy+` | [.spec.validations[].expression] | join(" ")`)
	assert.Contains(t, validations, "images.volumes.map(image, verifyImageSignatures(")
	assert.Contains(t, validations, "images.volumes.map(image, verifyAttestationSignatures(")
	assert.NotContains(t, validations, "images.containers", "its image is never a container's")

	// lab's and Backstage's policies keep reading containers
	assert.Contains(t, renderKyverno(t, "", `select(.metadata.name == "verify-lab-image") | [.spec.validations[].expression] | join(" ")`), "images.containers")
	assert.Empty(t, renderKyverno(t, "dev", policy+` | .metadata.name`))
}

// A fork that builds its own images sets config.json's image_source (docs/superpowers/specs/2026-12-17-portability-design.md):
// every signed-image policy then matches its owner's images and its own workflows' signatures
func TestSignedImagesFollowImageSource(t *testing.T) {
	cmd := exec.Command("bash", "-o", "pipefail", "-c",
		`scripts/render-chart system/kyverno prod --set-string global.imageSource=fork/lab | yq -N 'select(.kind == "ImageValidatingPolicy" and .metadata.name != "verify-ci-images") | .metadata.name + " " + .spec.matchImageReferences[0].glob + " " + (.spec.attestors[] | select(.name == "github") | .cosign.keyless.identities[0].subject)'`)
	cmd.Dir = repo.Root()
	out, err := cmd.Output()
	require.NoError(t, err)
	assert.Equal(t, strings.Join([]string{
		"verify-backstage-image ghcr.io/fork/homelab-backstage* https://github.com/fork/lab/.github/workflows/backstage-image.yaml@refs/heads/master",
		"verify-lab-image ghcr.io/fork/homelab-lab* https://github.com/fork/lab/.github/workflows/lab-image.yaml@refs/heads/master",
		"verify-tessdata-image ghcr.io/fork/homelab-tessdata-vie* https://github.com/fork/lab/.github/workflows/tessdata-image.yaml@refs/heads/master",
	}, "\n"), strings.TrimSpace(string(out)))
}
