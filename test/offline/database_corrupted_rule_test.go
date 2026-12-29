package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A damaged database shows only in its app's log: the rule knows the messages of the engines the homelab runs, as
// production logged them (2026-12-27, 2026-12-28), and no ordinary line that speaks of checksums or corruption
func TestDatabaseCorruptedRule(t *testing.T) {
	rules := render.Loki(t, "", `select(.kind == "ConfigMap" and .metadata.name == "loki-audit-rules") | .data["data-rules.yaml"]`)
	require.NotEmpty(t, rules, "no data-rules.yaml in ConfigMap loki-audit-rules")
	file := filepath.Join(t.TempDir(), "data-rules.yaml")
	require.NoError(t, os.WriteFile(file, []byte(rules), 0o600))
	for _, cmd := range [][]string{{"rules", "lint", file}, {"rules", "check", file}} {
		out, err := exec.Command("lokitool", cmd...).CombinedOutput()
		require.NoError(t, err, "lokitool %s: %s", cmd[1], out)
	}
	assert.Contains(t, rules, "alert: DatabaseCorrupted")
	assert.Contains(t, rules, "severity: critical")
	found := regexp.MustCompile("\\|~ `([^`]+)`").FindStringSubmatch(rules)
	require.Len(t, found, 2, "no line filter in the rule")
	filter := regexp.MustCompile(found[1])
	for _, line := range []string{
		`SqliteFailure(Error { code: DatabaseCorrupt, extended_code: 11 }, Some("database disk image is malformed"))`,
		`Critical RocksDB Error, error: Some(Error { message: "Corruption: block checksum mismatch: stored(context removed) = 3264643262, computed = 604096578`,
		`ERROR:  invalid page in block 12 of relation base/16384/2619`,
		`WARNING:  page verification failed, calculated checksum 20919 but expected 15254`,
		`ERROR:  could not read block 3 in file "base/5/16402": read only 0 of 8192 bytes`,
	} {
		assert.True(t, filter.MatchString(line), line)
	}
	for _, line := range []string{
		"info: Getting the checksum of /etc/nginx/conf.d/default.conf",
		"checking the repository for corruption: none found",
		"PRAGMA integrity_check: ok",
	} {
		assert.False(t, filter.MatchString(line), line)
	}
}
