#!/bin/sh
# The golden path's build (templates/pipeline.yaml), where the repository's own commands run: no credential here. It
# starts from the cache the step cache-fetch left ($WORK/cache.tgz), and a run that publishes leaves the new one there
# for cache-save. Inputs: DOMAIN, IMAGE, SHA, CONTEXT, CONTAINERFILE, PUBLISH, CACHE; WORK, the run's volume (/work);
# CACHE_ROOT, where Buildah keeps the directories of RUN --mount=type=cache (buildah-cache-<uid>); CACHE_LIMIT_MB,
# CACHE_PACKED_LIMIT_MB and CACHE_SPARE_MB, its limits
set -eu
work=${WORK:-/work}
root=${CACHE_ROOT:-/var/tmp}
limit=${CACHE_LIMIT_MB:-4096}
packed=${CACHE_PACKED_LIMIT_MB:-1024}
spare=${CACHE_SPARE_MB:-512}
ref="registry.$DOMAIN/$IMAGE:$SHA"

if [ "$CACHE" = true ] && [ -f "$work/cache.tgz" ]; then
	if tar -xzpf "$work/cache.tgz" -C "$root"; then
		echo "build: starting from the kept cache"
	else
		echo "build: the kept cache does not unpack, starting without it" >&2
		rm -rf "$root"/buildah-cache-*
	fi
fi
rm -f "$work/cache.tgz"
# Cargo rebuilds what is newer than its last build. A run that waited after its clone could bring back a cache made since,
# from other sources: from here on the sources are the newest
if [ "$CACHE" = true ]; then
	find "$work/src" -type f -exec touch -c {} +
fi

cd "$work/src"
buildah --storage-driver vfs build --isolation chroot -f "$CONTAINERFILE" -t "$ref" "$CONTEXT"
# The push step takes it from the run's volume
rm -rf "$work/image"
if [ "$PUBLISH" = true ]; then
	buildah --storage-driver vfs push "$ref" "oci:$work/image:built"
fi

# Packs Buildah's cache directories into the run's volume, or an empty one in their place when they grew past a limit
# (build tools seldom delete what they no longer use) or left the later steps too little room
keep_cache() {
	cd "$root" || return 1
	set -- buildah-cache-*
	[ -d "$1" ] || return 0
	size=$(du -smc "$@" | tail -1 | cut -f1)
	reason=
	if [ "$size" -gt "$limit" ]; then
		reason="$size MB, over $limit"
	# tar runs gzip itself, so either's failure is its own. posix: whole timestamps, which Cargo compares
	elif ! tar --format=posix -I 'gzip -1' -cf "$work/cache.tgz" "$@"; then
		return 1
	elif [ "$(($(wc -c <"$work/cache.tgz") / 1048576))" -gt "$packed" ]; then
		reason="over $packed MB compressed"
	elif [ "$(df -Pm "$work" | awk 'NR == 2 { print $4 }')" -lt "$spare" ]; then
		reason="less than $spare MB left on the run's volume"
	fi
	if [ -n "$reason" ]; then
		echo "build: the cache is too large ($reason): the next build starts empty"
		tar -czf "$work/cache.tgz" -T /dev/null
	fi
}

# Only a run that publishes keeps its cache: a pull request's commands must not write what a signed build reads. A cache
# that cannot be packed costs the next build time, never this one its image
if [ "$CACHE" = true ] && [ "$PUBLISH" = true ]; then
	if ! (keep_cache); then
		echo "build: the cache could not be packed" >&2
		rm -f "$work/cache.tgz"
	fi
fi
echo "build: $ref (to publish: $PUBLISH)"
