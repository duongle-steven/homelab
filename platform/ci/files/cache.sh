#!/bin/sh
# A repository's build cache in zot (templates/pipeline.yaml's cache-fetch and cache-save): one compressed file, an OCI
# artifact at cache/<repository>:latest. Neither step runs a command of the repository, so they may log in to zot.
# Losing the cache costs time, never the run. Inputs: MODE (fetch or save), DOMAIN, REPO, REGISTRY_USERNAME,
# REGISTRY_PASSWORD (zot-login.sh); WORK, the run's volume (/work)
set -eu
work=${WORK:-/work}
# The repository's own name, not .ci.yaml's image: a pull request could name another repository's there
remote="docker://registry.$DOMAIN/cache/${REPO##*/}:latest"
layout=$work/cache-artifact
rm -rf "$layout"

case "$MODE" in
fetch)
	rm -f "$work/cache.tgz"
	if zot_login && skopeo copy --retry-times 3 --authfile /auth/auth.json "$remote" "dir:$layout"; then
		# skopeo checked every digest; dir: names a layer's file by its own
		layer=$(sed -n 's/.*ci-cache\.v1\.tar+gzip","digest":"sha256:\([0-9a-f]\{64\}\)".*/\1/p' "$layout/manifest.json")
		if [ -n "$layer" ] && mv "$layout/$layer" "$work/cache.tgz"; then
			echo "cache: fetched $(($(wc -c <"$work/cache.tgz") / 1048576)) MB"
		else
			echo "cache: $remote is not a cache, the build starts empty" >&2
		fi
		rm -rf "$layout"
	else
		echo "cache: none to fetch, the build starts empty"
	fi
	;;
save)
	if [ ! -f "$work/cache.tgz" ]; then
		echo "cache: the build left none"
		exit 0
	fi
	blobs=$layout/blobs/sha256
	mkdir -p "$blobs"
	mv "$work/cache.tgz" "$blobs/cache"
	digest=$(sha256sum "$blobs/cache" | cut -d' ' -f1)
	size=$(wc -c <"$blobs/cache" | tr -d ' ')
	mv "$blobs/cache" "$blobs/$digest"
	printf '{}' >"$blobs/config"
	config=$(sha256sum "$blobs/config" | cut -d' ' -f1)
	mv "$blobs/config" "$blobs/$config"
	printf '%s' '{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","artifactType":"application/vnd.homelab.ci-cache.v1",' \
		'"config":{"mediaType":"application/vnd.oci.empty.v1+json","digest":"sha256:'"$config"'","size":2},' \
		'"layers":[{"mediaType":"application/vnd.homelab.ci-cache.v1.tar+gzip","digest":"sha256:'"$digest"'","size":'"$size"'}]}' >"$blobs/manifest"
	manifest=$(sha256sum "$blobs/manifest" | cut -d' ' -f1)
	bytes=$(wc -c <"$blobs/manifest" | tr -d ' ')
	mv "$blobs/manifest" "$blobs/$manifest"
	printf '{"imageLayoutVersion":"1.0.0"}' >"$layout/oci-layout"
	printf '%s' '{"schemaVersion":2,"manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"sha256:'"$manifest"'","size":'"$bytes"',' \
		'"annotations":{"org.opencontainers.image.ref.name":"cache"}}]}' >"$layout/index.json"
	zot_login
	skopeo copy --preserve-digests --retry-times 3 --authfile /auth/auth.json "oci:$layout:cache" "$remote"
	echo "cache: saved $((size / 1048576)) MB"
	;;
esac
