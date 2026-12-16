package offline

import (
	"os"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Every accepted CVE in .trivyignore.yaml has a reason and an expiry at most 90 days away, so it is looked at again
// (docs/how-to/operate/ci.md): the convention, checked (15a)
func TestTrivyIgnoreExpiry(t *testing.T) {
	raw, err := os.ReadFile(repo.Root() + "/.trivyignore.yaml")
	require.NoError(t, err)
	var ignore struct {
		Vulnerabilities []struct {
			ID        string `yaml:"id"`
			Statement string `yaml:"statement"`
			ExpiredAt string `yaml:"expired_at"`
		} `yaml:"vulnerabilities"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &ignore))
	limit := time.Now().AddDate(0, 0, 90)
	for _, v := range ignore.Vulnerabilities {
		assert.NotEmpty(t, v.Statement, "%s has no statement", v.ID)
		expiry, err := time.Parse(time.DateOnly, v.ExpiredAt)
		if assert.NoError(t, err, "%s: expired_at %q is not a date", v.ID, v.ExpiredAt) {
			assert.False(t, expiry.After(limit), "%s expires %s, more than 90 days away", v.ID, v.ExpiredAt)
		}
	}
}

// The cluster's scans (system/trivy-operator's ignore file) accept the same CVEs as CI's, until the same day: kept in
// step by hand, checked here (15e)
func TestTrivyIgnoreInStep(t *testing.T) {
	entries := func(raw string) []string {
		var ignore struct {
			Vulnerabilities []struct {
				ID        string `yaml:"id"`
				ExpiredAt string `yaml:"expired_at"`
			} `yaml:"vulnerabilities"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(raw), &ignore))
		var out []string
		for _, v := range ignore.Vulnerabilities {
			out = append(out, v.ID+" "+v.ExpiredAt[:min(10, len(v.ExpiredAt))])
		}
		return out
	}
	raw, err := os.ReadFile(repo.Root() + "/.trivyignore.yaml")
	require.NoError(t, err)
	cluster := render.Yq(t, "system/trivy-operator", "", `select(.kind == "ConfigMap" and .metadata.name == "trivy-operator-trivy-config") | .data["trivy.ignoreFile"]`)
	assert.ElementsMatch(t, entries(string(raw)), entries(cluster), ".trivyignore.yaml and system/trivy-operator/values.yaml's ignore file")
}
