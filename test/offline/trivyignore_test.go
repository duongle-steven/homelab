package offline

import (
	"os"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Every accepted CVE in .trivyignore.yaml has a reason and an expiry at most 90 days away, so it is looked at again
// (docs/how-to-guides/ci.md): the convention, checked (15a)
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
