#!/bin/sh
# The golden path's build (templates/pipeline.yaml), where the repository's own commands run: no credential here. It
# starts from the cache the step cache-fetch left ($WORK/cache.tgz), and a run that publishes leaves the new one there
# for cache-save. Inputs: DOMAIN, IMAGE, SHA, CONTEXT, CONTAINERFILE, PUBLISH, CACHE; WORK, the run's volume (/work);
# CACHE_ROOT, where Buildah keeps the directories of RUN --mount=type=cache (buildah-cache-<uid>); CACHE_LIMIT_MB
set -eu
work=${WORK:-/work}
root=${CACHE_ROOT:-/var/tmp}
limit=${CACHE_LIMIT_MB:-4096}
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

cd "$work/src"
buildah --storage-driver vfs build --isolation chroot -f "$CONTAINERFILE" -t "$ref" "$CONTEXT"
# The push step takes it from the run's volume
rm -rf "$work/image"
if [ "$PUBLISH" = true ]; then
	buildah --storage-driver vfs push "$ref" "oci:$work/image:built"
fi

# Only a run that publishes keeps its cache: a pull request's commands must not write what a signed build reads. A cache
# that cannot be packed costs the next build time, never this one its image
if [ "$CACHE" = true ] && [ "$PUBLISH" = true ]; then
	cd "$root"
	set -- buildah-cache-*
	if [ -d "$1" ]; then
		size=$(du -smc "$@" | tail -1 | cut -f1)
		if [ "$size" -gt "$limit" ]; then
			# Build tools seldom delete what they no longer use: start again from nothing
			echo "build: the cache grew to $size MB (limit $limit): the next build starts empty"
			rm -rf "$@"
			mkdir "$1"
		fi
		# posix: whole timestamps, which Cargo compares
		if tar --format=posix -cf - "$@" | gzip -1 >"$work/cache.tgz.part" && gzip -t "$work/cache.tgz.part"; then
			mv "$work/cache.tgz.part" "$work/cache.tgz"
		else
			echo "build: the cache could not be packed" >&2
			rm -f "$work/cache.tgz.part"
		fi
	fi
fi
echo "build: $ref (to publish: $PUBLISH)"
