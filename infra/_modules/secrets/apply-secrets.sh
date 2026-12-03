#!/bin/sh
# Applies the Secrets OpenTofu rendered (a v1 List). They come through the environment and reach kubectl on stdin:
# never in an argument or a file. OpenTofu hides this provisioner's whole output (MANIFEST is sensitive), so kubectl's
# errors (names and reasons, never values) are kept in a file for the failure to be read
set -eu
: "${KUBECONFIG:?}" "${MANIFEST:?}"
errors=${XDG_STATE_HOME:-$HOME/.local/state}/homelab/apply-secrets.err
mkdir -p "$(dirname "$errors")"
if ! printf '%s' "$MANIFEST" | kubectl apply --server-side --field-manager=infra-secrets -f - >/dev/null 2>"$errors"; then
  echo "kubectl apply failed: see $errors" >&2
  exit 1
fi
rm -f "$errors"
echo "Secrets applied"
