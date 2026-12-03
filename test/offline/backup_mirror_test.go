package offline

import (
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/stretchr/testify/assert"
)

// system/backup-mirror (threat model G9): a daily rclone sync CronJob reading R2 / writing B2, its credentials from
// OpenBao, with staleness and failure alerts (docs/superpowers/specs/2026-12-03-backup-mirror-design.md).
func TestBackupMirror(t *testing.T) {
	get := func(expr string) string { return render.Yq(t, "system/backup-mirror", "", expr) }

	assert.Equal(t, "backup-mirror", get(`select(.kind == "CronJob") | .metadata.name`))
	assert.Contains(t, get(`select(.kind == "CronJob") | .spec.jobTemplate.spec.template.spec.containers[0].image`),
		"rclone/rclone:", "the rclone image is pinned")
	assert.Equal(t, "backup-mirror/rclone",
		get(`select(.kind == "ExternalSecret") | .spec.data[0].remoteRef.key`), "reads OpenBao backup-mirror/rclone")
	assert.Equal(t, "openbao",
		get(`select(.kind == "ExternalSecret") | .spec.secretStoreRef.name`))
	alerts := get(`select(.kind == "PrometheusRule") | .spec.groups[].rules[].alert`)
	assert.Contains(t, alerts, "BackupMirrorStale")
	assert.Contains(t, alerts, "BackupMirrorFailed")
}

// The component is production-only: the sandbox render has no workload (it never deploys there; Argo CD also excludes it).
func TestBackupMirrorSandboxEmpty(t *testing.T) {
	assert.Empty(t, render.Yq(t, "system/backup-mirror", "dev", `select(.kind == "CronJob") | .metadata.name`),
		"backup-mirror renders no CronJob in the sandbox")
}
