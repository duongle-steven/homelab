package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderVelero(t *testing.T, target, env, expr string, helmArgs ...string) string {
	t.Helper()
	if env == "" {
		env = "prod"
	}
	// The same render queried again is rendered once (render.Yq's cache): the package must fit go test's timeout
	if len(helmArgs) == 0 {
		return render.Yq(t, target, env, expr)
	}
	cmd := exec.Command("sh", append([]string{"-c", `scripts/render-chart "$@" | yq -N "$0"`, expr, target, env}, helmArgs...)...)
	cmd.Dir = repo.Root()
	// stdout only: helm may report a chart it pulled on stderr
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	return strings.TrimSpace(string(out))
}

// Velero's data mover (Kopia) takes the endpoint only from the location's s3Url, and without it dials AWS: the sandbox's
// S3 server is in its values, production's R2 endpoint (with the account id) only comes from the bootstrap, through the
// cluster Secret's backupS3Url (BACKUP_S3_URL for scripts/env-values offline)
func TestVeleroLocationEndpoint(t *testing.T) {
	s3Url := `select(.kind == "BackupStorageLocation" and .metadata.name == "default") | .spec.config.s3Url`
	assert.Equal(t, "http://s3.velero:7070", renderVelero(t, "system/velero", "dev", s3Url))
	assert.Equal(t, "null", renderVelero(t, "system/velero", "prod", s3Url), "an endpoint in git")
	// The chart's own location is off: one location, the wrapper's
	assert.Equal(t, "default", renderVelero(t, "system/velero", "prod", `select(.kind == "BackupStorageLocation") | .metadata.name`))
	t.Setenv("BACKUP_S3_URL", "https://account.r2.cloudflarestorage.com")
	assert.Equal(t, "https://account.r2.cloudflarestorage.com", renderVelero(t, "system/velero", "prod", s3Url))
}

// docs/superpowers/specs/2026-10-22-backups-design.md, decisions 2, 3, 6, 8 and 9
func TestVeleroRender(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		t.Run("env="+env, func(t *testing.T) {
			get := func(expr string) string { return renderVelero(t, "system/velero", env, expr) }
			// Every new cluster starts unable to write or delete backups; lab backup enable switches it
			assert.Equal(t, "ReadOnly", get(`select(.kind == "BackupStorageLocation" and .metadata.name == "default") | .spec.accessMode`))
			schedule := `select(.kind == "Schedule" and .metadata.name == "daily") | `
			assert.Equal(t, "true", get(schedule+`.spec.paused`))
			assert.Equal(t, "87600h0m0s", get(schedule+`.spec.template.ttl`))
			assert.Equal(t, "true", get(schedule+`.spec.template.snapshotMoveData`))
			assert.Equal(t, "daily", get(schedule+`.spec.template.labelSelector.matchLabels["homelab/backup"]`))
			// Volumes only: git rebuilds every other resource
			assert.Equal(t, "persistentvolumeclaims,persistentvolumes", get(schedule+`.spec.template.includedResources | join(",")`))
			assert.Regexp(t, `^CRON_TZ=\S+ 0 2 \* \* \*$`, get(schedule+`.spec.schedule`))
			// Restores with the app stopped: WaitForFirstConsumer volumes must not wait for a consumer pod
			assert.Contains(t, get(`select(.kind == "ConfigMap" and .metadata.name == "velero-node-agent-config") | .data["node-agent-config.json"]`), `"ignoreDelayBinding":true`)
			assert.Contains(t, get(`select(.kind == "DaemonSet" and .metadata.name == "node-agent") | .spec.template.spec.containers[0].args | join(" ")`), "--node-agent-configmap=velero-node-agent-config")
			// Velero creates a default repository password when its Secret is missing: the pod waits for OpenBao's
			assert.Equal(t, "velero-repo-credentials", get(`select(.kind == "Deployment" and .metadata.name == "velero") | .spec.template.spec.volumes[] | select(.name == "repo-credentials") | .secret.secretName`))
			for _, job := range []string{"prune", "snapshots"} {
				assert.Equal(t, "CronJob", get(`select(.kind == "CronJob" and .metadata.name == "`+job+`") | .kind`), job)
			}
			assert.Equal(t, "VeleroNoRecentBackup", get(`select(.kind == "PrometheusRule") | .spec.groups[].rules[] | select(.alert == "VeleroNoRecentBackup") | .alert`))
			s3 := get(`select(.kind == "Deployment" and .metadata.name == "s3") | .metadata.name`)
			if env == "dev" {
				assert.Equal(t, "s3", s3, "the sandbox's S3 server")
			} else {
				assert.Empty(t, s3, "production uses R2")
			}
		})
	}
	t.Run("egress to R2", func(t *testing.T) {
		out, err := exec.Command("yq", `.internet.velero[].port`, repo.Root()+"/system/egress/values.yaml").Output()
		require.NoError(t, err)
		assert.Equal(t, "443", strings.TrimSpace(string(out)))
	})
}

// OpenBao's hourly raft snapshot lands in a volume of its own, the one Velero copies (spec decision 5)
func TestOpenBaoSnapshotJob(t *testing.T) {
	get := func(expr string) string { return renderVelero(t, "platform/openbao", "", expr) }
	assert.Equal(t, "55 * * * *", get(`select(.kind == "CronJob" and .metadata.name == "openbao-snapshot") | .spec.schedule`))
	assert.Equal(t, "daily", get(`select(.kind == "PersistentVolumeClaim" and .metadata.name == "openbao-snapshots") | .metadata.labels["homelab/backup"]`))
	assert.Contains(t, get(`select(.kind == "CronJob" and .metadata.name == "openbao-snapshot") | .spec.jobTemplate.spec.template.spec.containers[0].args | join(" ")`), "raft snapshot save")
}

// lab backup restore pauses one Application, and lab backup enable's two fields survive syncs (spec decision 8)
func TestArgoCDBackupSync(t *testing.T) {
	for _, env := range []string{"", "dev"} {
		for _, appSet := range []string{"root", "apps"} {
			assert.Equal(t, "/spec/syncPolicy/automated", renderVelero(t, "system/argocd", env,
				`select(.kind == "ApplicationSet" and .metadata.name == "`+appSet+`") | .spec.ignoreApplicationDifferences[].jsonPointers[]`), env+" "+appSet)
		}
		patch := renderVelero(t, "system/argocd", env, `select(.kind == "ApplicationSet" and .metadata.name == "root") | .spec.templatePatch`)
		assert.Regexp(t, `(?s)eq \.path\.basename "velero".*kind: BackupStorageLocation\s+jsonPointers: \[/spec/accessMode\].*kind: Schedule\s+jsonPointers: \[/spec/paused\]`, patch)
	}
}

// csi-hostpath keeps volumes where k3d mounts the host's disk: the node container's own overlayfs refuses the
// idmapped mounts of pods in user namespaces (step 10e's Buildah steps failed with MOUNT_ATTR_IDMAP)
func TestCSIHostPathDataOnNodeDisk(t *testing.T) {
	cmd := exec.Command("bash", "-o", "pipefail", "-c", `scripts/render-chart system/csi-hostpath dev | yq -N 'select(.kind == "StatefulSet" or .kind == "DaemonSet") | .spec.template.spec.volumes[] | select(.name == "csi-data-dir") | .hostPath.path'`)
	cmd.Dir = repo.Root()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	assert.Equal(t, "/var/lib/rancher/k3s/storage/csi-hostpath", strings.TrimSpace(string(out)))
}

// exposerPod is the pod Velero's data mover creates for a DataUpload or DataDownload (v1.18's pkg/exposer): root, no
// seccomp profile and no container securityContext, none of it configurable
func exposerPod(name, group string) string {
	return `apiVersion: v1
kind: Pod
metadata:
  name: ` + name + `
  namespace: velero
  labels:
    velero.io/exposer-pod-group: ` + group + `
spec:
  securityContext:
    runAsUser: 0
  containers:
    - name: ` + name + `
      image: velero/velero:v1.18.4
      command: [/velero, data-mover, backup]
`
}

// Kyverno refuses at admission (Enforce, 12b-3a): the data mover's backup and restore pods pass through their exception,
// or every off-site copy and restore of a volume fails (the sandbox's Rotation scheduled, 2026-12-02: PartiallyFailed)
func TestVeleroDataMoverPodsPassPolicy(t *testing.T) {
	t.Parallel()
	var docs []string
	for _, name := range strings.Fields(renderVelero(t, "system/velero", "", `select(.kind == "PolicyException") | .metadata.name`)) {
		docs = append(docs, renderVelero(t, "system/velero", "", `select(.kind == "PolicyException" and .metadata.name == "`+name+`")`))
	}
	exceptions := strings.Join(docs, "\n---\n")
	workloads := exceptions + "\n---\n" + exposerPod("daily-1796246637-5snw8", "snapshot-exposer") + "---\n" +
		exposerPod("restore-1796246637-x7k2p", "generic-restore-exposer")
	file := filepath.Join(t.TempDir(), "workloads.yaml")
	require.NoError(t, os.WriteFile(file, []byte(workloads), 0o644))
	out, err := runCheck(t, "check-policy", repo.Root(), "WORKLOADS="+file)
	assert.NoError(t, err, out)

	// Only the data mover's pods: the same pod without its label still fails
	unlabelled := strings.Replace(exposerPod("daily-1796246637-5snw8", "snapshot-exposer"), "    velero.io/exposer-pod-group: snapshot-exposer\n", "    app: other\n", 1)
	require.NoError(t, os.WriteFile(file, []byte(exceptions+"\n---\n"+unlabelled), 0o644))
	out, err = runCheck(t, "check-policy", repo.Root(), "WORKLOADS="+file)
	assert.Error(t, err, "an unlabelled root pod in velero passed:\n%s", out)
}
