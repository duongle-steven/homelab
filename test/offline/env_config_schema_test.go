package offline

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/require"
)

// Every environment's config.json follows infra/config.schema.json, and a field the schema does not know fails
func TestConfigSchemaCoversEnvironments(t *testing.T) {
	root := repo.Root()
	run := func(files ...string) ([]byte, error) {
		cmd := exec.Command(filepath.Join(root, "scripts", "check-env-config"), append([]string{"--schema-only"}, files...)...)
		cmd.Dir = root
		return cmd.CombinedOutput()
	}
	out, err := run()
	require.NoError(t, err, string(out))

	raw, err := os.ReadFile(filepath.Join(root, "infra", "sandbox", "cluster", "config.json"))
	require.NoError(t, err)
	bad := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(bad, append(raw[:len(raw)-2], []byte(`, "unknown_field": 1}`)...), 0o644))
	out, err = run(bad)
	require.Error(t, err, string(out))
	require.Contains(t, string(out), "unknown_field")
}

// network.dns_over_tls takes strict, opportunistic or off; dns_servers only without strict (plain resolvers under
// strict DoT never answer)
func TestConfigSchemaDNSOverTLS(t *testing.T) {
	root := repo.Root()
	raw, err := os.ReadFile(filepath.Join(root, "infra", "sandbox", "cluster", "config.json"))
	require.NoError(t, err)
	var config map[string]any
	require.NoError(t, json.Unmarshal(raw, &config))
	check := func(network map[string]any) ([]byte, error) {
		n := map[string]any{}
		for k, v := range config["network"].(map[string]any) {
			n[k] = v
		}
		for k, v := range network {
			n[k] = v
		}
		c := map[string]any{}
		for k, v := range config {
			c[k] = v
		}
		c["network"] = n
		body, err := json.Marshal(c)
		require.NoError(t, err)
		file := filepath.Join(t.TempDir(), "config.json")
		require.NoError(t, os.WriteFile(file, body, 0o644))
		cmd := exec.Command(filepath.Join(root, "scripts", "check-env-config"), "--schema-only", file)
		cmd.Dir = root
		return cmd.CombinedOutput()
	}
	for _, ok := range []map[string]any{{"dns_over_tls": "strict"}, {"dns_over_tls": "opportunistic"},
		{"dns_over_tls": "off", "dns_servers": []string{"10.0.0.1"}}} {
		out, err := check(ok)
		require.NoError(t, err, "%v: %s", ok, out)
	}
	for _, bad := range []map[string]any{{"dns_over_tls": "plain"}, {"dns_over_tls": "strict", "dns_servers": []string{"10.0.0.1"}}} {
		out, err := check(bad)
		require.Error(t, err, "%v: %s", bad, out)
	}
}

// A chart or app file naming this repository's owner fails check-env-config, but an image pinned by digest (content a
// fork repins) and comments (docs/superpowers/specs/2026-12-17-portability-design.md)
func TestEnvConfigRefusesOwner(t *testing.T) {
	root := repo.Root()
	check := func(body string) ([]byte, error) {
		file := filepath.Join(t.TempDir(), "values.yaml")
		require.NoError(t, os.WriteFile(file, []byte(body), 0o644))
		cmd := exec.Command(filepath.Join(root, "scripts", "check-env-config"), "--owner-only", file)
		cmd.Dir = root
		return cmd.CombinedOutput()
	}
	out, err := check("subject: https://github.com/duongle-steven/x/.github/workflows/a.yaml\n")
	require.Error(t, err, string(out))
	for _, ok := range []string{
		"image: ghcr.io/duongle-steven/homelab-lab@sha256:" + strings.Repeat("a", 64) + "\n",
		"      repository: duongle-steven/homelab-backstage\n",
		"# built by duongle-steven/homelab's workflow\n",
	} {
		out, err := check(ok)
		require.NoError(t, err, "%q: %s", ok, out)
	}
}

// The ApplicationSets read network.dns_over_tls under missingkey=error, so the schema requires it (an absent field
// would pass the schema and fail every render), and dns_servers names at least one resolver
func TestConfigSchemaRequiresDNSOverTLS(t *testing.T) {
	root := repo.Root()
	raw, err := os.ReadFile(filepath.Join(root, "infra", "sandbox", "cluster", "config.json"))
	require.NoError(t, err)
	check := func(edit func(network map[string]any)) ([]byte, error) {
		var config map[string]any
		require.NoError(t, json.Unmarshal(raw, &config))
		edit(config["network"].(map[string]any))
		body, err := json.Marshal(config)
		require.NoError(t, err)
		file := filepath.Join(t.TempDir(), "config.json")
		require.NoError(t, os.WriteFile(file, body, 0o644))
		cmd := exec.Command(filepath.Join(root, "scripts", "check-env-config"), "--schema-only", file)
		cmd.Dir = root
		return cmd.CombinedOutput()
	}
	out, err := check(func(n map[string]any) { delete(n, "dns_over_tls") })
	require.Error(t, err, string(out))
	out, err = check(func(n map[string]any) { n["dns_over_tls"] = "off"; n["dns_servers"] = []string{} })
	require.Error(t, err, string(out))
}
