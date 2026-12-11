package offline

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/duongle-steven/homelab/test/internal/testenv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Gateway public's external-dns target is the record OpenTofu makes for the Tunnel (infra/_modules/cloudflare's
// cloudflare_dns_record.tunnel, whose tofu test pins homelab-tunnel.<domain>): when they differed, external-dns pointed
// every public host at a name that did not exist and Cloudflare answered 1016 (the first production deploy)
func TestPublicTunnelTarget(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(repo.Root() + "/infra/production/cluster/config.json")
	require.NoError(t, err)
	var config testenv.Config
	require.NoError(t, json.Unmarshal(raw, &config))
	require.NotEmpty(t, config.Domain)

	cmd := exec.Command("bash", "-o", "pipefail", "-c",
		`scripts/render-chart system/istio-system | yq -N 'select(.kind == "Gateway" and .metadata.name == "public") | .metadata.annotations["external-dns.kubernetes.io/target"]'`)
	cmd.Dir = repo.Root()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	assert.Equal(t, "homelab-tunnel."+config.Domain, strings.TrimSpace(string(out)))
}
