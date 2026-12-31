#!/bin/sh
# Sourced into the skopeo steps' scripts (templates/pipeline.yaml): the login goes to a file of the pod's memory, never
# into an argument. Retried like status.sh: a new pod's first lookups can race ztunnel's DNS proxy
zot_login() {
	try=1
	until printf '%s' "$REGISTRY_PASSWORD" |
		skopeo login --authfile /auth/auth.json --username "$REGISTRY_USERNAME" --password-stdin "registry.$DOMAIN"; do
		[ "$try" -lt 5 ] || return 1
		try=$((try + 1))
		sleep 3
	done
}
