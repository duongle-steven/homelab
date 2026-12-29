#!/bin/sh
# Argo CD's in-cluster cluster Secret, carrying what OpenTofu knows for the ApplicationSets (the GitOps Bridge pattern):
# their clusters generators select it by homelab/bootstrap and read its annotations with dot access, so a missing one
# fails instead of rendering empty. Every annotation is always written. Nothing deletes it: unmatched, every
# ApplicationSet would delete its Applications.
# Env: REPOSITORY (required: the homelab repository Argo CD syncs), BRANCH (required: sandbox, testbed or master),
# REVISION (optional: a commit overriding BRANCH, just dev --revision), BACKUP_S3_URL (optional: production's R2
# endpoint), FOOTBALL_HOST (optional: resolve-host.sh's answer), SANDBOX_GROUPS (optional, space-separated: the sandbox's deploy groups of test/scopes.yaml, one label
# homelab/group-<name> each), STAGE (required:
# platform or all, resolve-stage.sh's answer; the label homelab/stage gates whatever deploys an app, step 12b-2)
set -eu
: "${REPOSITORY:?REPOSITORY is required}" "${BRANCH:?BRANCH is required}" "${STAGE:?STAGE is required}"
# shellcheck disable=SC2086 # one group per word, never a glob
groups=$(set -f; printf '%s\n' ${SANDBOX_GROUPS:-} | sort -u | jq -R . | jq -s .)
jq -n --arg repository "$REPOSITORY" --arg revision "${REVISION:-$BRANCH}" --arg backup "${BACKUP_S3_URL:-}" \
	--arg football "${FOOTBALL_HOST:-}" --arg stage "$STAGE" --argjson groups "$groups" '{
  apiVersion: "v1",
  kind: "Secret",
  metadata: {
    name: "in-cluster",
    namespace: "argocd",
    labels: ({"argocd.argoproj.io/secret-type": "cluster", "homelab/bootstrap": "true", "homelab/stage": $stage}
      + ([$groups[] | select(. != "") | {key: ("homelab/group-" + .), value: "true"}] | from_entries)),
    annotations: {repository: $repository, revision: $revision, backupS3Url: $backup, footballHost: $football}
  },
  stringData: {name: "in-cluster", server: "https://kubernetes.default.svc"}
}' | yq -P
