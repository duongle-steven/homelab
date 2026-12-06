package offline

import "testing"

// The backup module's B2 mirror bucket, its restricted key and the read-only R2 token plan as intended against mock
// providers (infra/_modules/backup/tests), so no Backblaze or Cloudflare credentials are needed to check them.
func TestBackupMirrorTofu(t *testing.T) {
	tofuTest(t, "infra/_modules/backup")
}
