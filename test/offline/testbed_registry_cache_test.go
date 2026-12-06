package offline

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The testbed's nodes pull through the sandbox's caches (docs/superpowers/specs/2026-12-03-testbed-registry-cache-design.md):
// config.json's registry_mirrors become k3s's registries.yaml, whose change restarts k3s; without them (production)
// there is no such file and the nodes pull directly
func TestMetalRegistryMirrors(t *testing.T) {
	metalEval(t)
	for _, c := range []struct {
		name, mirrors string
		want          map[string]any
	}{
		{"none", "", nil},
		{"mirrors", `, "registry_mirrors": {"docker.io": "http://10.0.0.1:5101", "quay.io": "http://10.0.0.1:5103"}`, map[string]any{
			"docker.io": map[string]any{"endpoint": []any{"http://10.0.0.1:5101"}},
			"quay.io":   map[string]any{"endpoint": []any{"http://10.0.0.1:5103"}},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			out, err := exec.Command("cp", "-r", filepath.Join(repo.Root(), metalFlake)+"/.", dir).CombinedOutput()
			require.NoError(t, err, string(out))
			for name, body := range map[string]string{
				"hosts.json": `{"node-a": {"mac_address": "02:00:00:00:00:01", "ip": "10.0.0.11"}}`,
				"cluster.json": `{"init_host": "node-a", "vip": "10.0.0.10", "network": {"prefix_length": 24, "gateway": "10.0.0.1"},
					"service_vips": {"gateway": "10.0.0.2", "wireguard": "10.0.0.3"}, "domain": "example.test", "timezone": "Asia/Ho_Chi_Minh"` + c.mirrors + `}`,
				"authorized_keys": "ssh-ed25519 AAAAfixture fixture\n",
			} {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
			}
			got, err := exec.Command("nix", "eval", "--json", "--no-write-lock-file", "path:"+dir+"#nixosConfigurations.node-a.config",
				"--apply", `c: { registries = (c.environment.etc."rancher/k3s/registries.yaml" or { text = ""; }).text;
					restart = map toString c.systemd.services.k3s.restartTriggers; }`).Output()
			require.NoError(t, err)
			var node struct {
				Registries string   `json:"registries"`
				Restart    []string `json:"restart"`
			}
			require.NoError(t, json.Unmarshal(got, &node))
			if c.want == nil {
				assert.Empty(t, node.Registries)
				assert.Len(t, node.Restart, 1, "only the audit policy restarts k3s")
				return
			}
			var registries struct {
				Mirrors map[string]any `json:"mirrors"`
			}
			require.NoError(t, json.Unmarshal([]byte(node.Registries), &registries), node.Registries)
			assert.Equal(t, c.want, registries.Mirrors)
			assert.Len(t, node.Restart, 2, "registries.yaml restarts k3s too")
		})
	}
}

// The testbed's mirrors are the bridge's address and the k3d module's cache ports, one per cached registry; production
// has none
func TestTestbedMirrorsAreTheCaches(t *testing.T) {
	read := func(env string) map[string]any {
		raw, err := os.ReadFile(filepath.Join(repo.Root(), "infra", env, "cluster", "config.json"))
		require.NoError(t, err)
		var config map[string]any
		require.NoError(t, json.Unmarshal(raw, &config))
		return config
	}
	assert.NotContains(t, read("production"), "registry_mirrors", "production pulls directly")
	testbed := read("testbed")
	gateway := testbed["network"].(map[string]any)["gateway"].(string)
	mirrors, _ := testbed["registry_mirrors"].(map[string]any)

	k3d, err := os.ReadFile(filepath.Join(repo.Root(), "infra/_modules/k3d/main.tf"))
	require.NoError(t, err)
	caches := map[string]string{}
	for _, m := range regexp.MustCompile(`"([a-z0-9.-]+)"\s*=\s*\{\s*remote\s*=\s*"[^"]+",\s*port\s*=\s*(\d+)\s*\}`).FindAllStringSubmatch(string(k3d), -1) {
		caches[m[1]] = "http://" + gateway + ":" + m[2]
	}
	require.NotEmpty(t, caches, "the k3d module's caches")
	got := map[string]string{}
	var names []string
	for host, endpoint := range mirrors {
		got[host] = endpoint.(string)
		names = append(names, host)
	}
	sort.Strings(names)
	assert.Equal(t, caches, got, "infra/testbed/cluster/config.json's registry_mirrors (%v)", names)
}
