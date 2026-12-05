package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/duongle-steven/homelab/test/internal/repo"
)

// withSecrets runs scripts/with-secrets with a references file and a stub reader that answers op://v/<item>/<field>
// with "<item>-<field>-value" and fails on an item named missing
func withSecrets(t *testing.T, refs string, args ...string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "secrets.env")
	require.NoError(t, os.WriteFile(file, []byte(refs), 0o600))
	reader := filepath.Join(dir, "reader")
	require.NoError(t, os.WriteFile(reader, []byte(`#!/bin/sh
case "$1" in */missing/*) echo "no item" >&2; exit 1 ;; esac
printf '%s' "$1" | sed 's|^op://[^/]*/||; s|/|-|; s|$|-value|'
`), 0o755))
	cmd := exec.Command(filepath.Join(repo.Root(), "scripts/with-secrets"), args...)
	cmd.Env = append(os.Environ(), "HOMELAB_SECRETS_FILE="+file, "HOMELAB_SECRET_READER="+reader)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Each reference reaches the command as its value, with HOMELAB_SECRETS=production; comments and blanks are skipped
func TestWithSecretsResolves(t *testing.T) {
	out, err := withSecrets(t, "# a comment\n\nTAILSCALE_OAUTH_CLIENT_SECRET=op://Homelab/tailscale-oauth/credential\n"+
		"HOMELAB_WEATHER_LOCATION=op://Homelab/weather/location\n",
		"sh", "-c", `printf '%s|%s|%s' "$TAILSCALE_OAUTH_CLIENT_SECRET" "$HOMELAB_WEATHER_LOCATION" "$HOMELAB_SECRETS"`)
	require.NoError(t, err, out)
	assert.Equal(t, "tailscale-oauth-credential-value|weather-location-value|production", out)
}

// A reference that does not resolve stops before the command, naming the variable, never printing a value
func TestWithSecretsFailsClosed(t *testing.T) {
	out, err := withSecrets(t, "B2_APPLICATION_KEY_ID=op://Homelab/b2/username\nB2_APPLICATION_KEY=op://Homelab/missing/credential\n",
		"sh", "-c", "echo ran")
	assert.Error(t, err)
	assert.Contains(t, out, "B2_APPLICATION_KEY")
	assert.NotContains(t, out, "ran")
	assert.NotContains(t, out, "b2-username-value")
}

// A line that is not VAR=reference is refused rather than guessed
func TestWithSecretsRefusesBadLine(t *testing.T) {
	out, err := withSecrets(t, "export FOO=bar baz\n", "true")
	assert.Error(t, err)
	assert.Contains(t, out, "line 1")
}

// .envrc loads only the local environments' passphrase: production's values come through scripts/with-secrets
func TestEnvrcLoadsNoProductionSecret(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(repo.Root(), ".envrc"))
	require.NoError(t, err)
	envrc := string(body)
	assert.Contains(t, envrc, "~/.config/homelab/local-state.env")
	for _, f := range []string{"state.env", "tailscale.env", "b2.env", "secrets.env"} {
		assert.NotContains(t, envrc, "/homelab/"+f, ".envrc loads %s", f)
	}
}

// A production unit refuses to run outside scripts/with-secrets: the local passphrase would fail to decrypt its state,
// or encrypt a new unit's state with the wrong key
func TestProductionStateNeedsWithSecrets(t *testing.T) {
	root := stateTree(t)
	unit := filepath.Join(root, "infra/production/marker")
	require.NoError(t, os.MkdirAll(unit, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(unit, "terragrunt.hcl"), []byte(`include "root" {
  path = find_in_parent_folders("root.hcl")
}
terraform {
  source = "${find_in_parent_folders("_modules")}//marker"
}
`), 0o644))
	run := func(extra ...string) string {
		cmd := exec.Command("terragrunt", "plan", "--non-interactive", "--log-level", "error")
		cmd.Dir = unit
		cmd.Env = append(append(stateEnv(passphraseA, ""), "HOMELAB_CLOUDFLARE_OFFLINE=1", "HOMELAB_LAB=false"), extra...)
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	assert.Contains(t, run(), "run production through scripts/with-secrets")
	assert.NotContains(t, run("HOMELAB_SECRETS=production"), "run production through scripts/with-secrets")
}
