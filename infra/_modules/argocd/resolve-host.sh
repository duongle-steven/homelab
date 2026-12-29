#!/bin/sh
# The first label of the football-club app's public host, which stays out of git (annotation footballHost on the
# cluster Secret; docs/superpowers/specs/2026-12-29-football-club-design.md). A deploy that names none keeps the
# cluster's: the site's passkeys are bound to its address. Empty: the app file's own default.
# Usage: resolve-host.sh <requested (empty: keep)> <the cluster's current one (empty: none)>
set -eu
requested=${1:-}
case "$requested" in
*[!a-z0-9-]* | -* | *-)
	# Never the value: it is private
	echo "resolve-host: HOMELAB_FOOTBALL_HOST is not one DNS label (a-z, 0-9 and inner hyphens)" >&2
	exit 1
	;;
esac
if [ "${#requested}" -gt 63 ]; then
	echo "resolve-host: HOMELAB_FOOTBALL_HOST is longer than a DNS label's 63 characters" >&2
	exit 1
fi
echo "${requested:-${2:-}}"
