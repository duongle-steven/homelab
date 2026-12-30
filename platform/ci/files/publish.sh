#!/bin/sh
# Tags the signed image with its commit (templates/pipeline.yaml's publish step): the manifest the push step pushed, read by
# its digest and put back unchanged under the tag, so the tag names the digest sign.sh signed. Inputs: DOMAIN, IMAGE,
# SHA, DIGEST, REGISTRY_USERNAME, REGISTRY_PASSWORD; WORK, the run's volume (/work)
set -eu
# Retried like status.sh: a new pod's first lookups can race ztunnel's DNS proxy, and each request may be repeated
work=${WORK:-/work}
registry="https://registry.$DOMAIN/v2/$IMAGE/manifests"
accept="application/vnd.oci.image.index.v1+json,application/vnd.oci.image.manifest.v1+json"
accept="$accept,application/vnd.docker.distribution.manifest.list.v2+json,application/vnd.docker.distribution.manifest.v2+json"
type=$(curl -fsS --retry 5 --retry-all-errors -u "$REGISTRY_USERNAME:$REGISTRY_PASSWORD" -H "Accept: $accept" -o "$work/manifest" -w '%{content_type}' \
  "$registry/$DIGEST")
curl -fsS --retry 5 --retry-all-errors -u "$REGISTRY_USERNAME:$REGISTRY_PASSWORD" -X PUT -H "Content-Type: $type" --data-binary @"$work/manifest" \
  -o /dev/null "$registry/$SHA"
# The digest under the tag must be the signed one: a registry that rewrote the manifest would leave it unsigned
tagged=$(curl -fsS --retry 5 --retry-all-errors -u "$REGISTRY_USERNAME:$REGISTRY_PASSWORD" -H "Accept: $accept" -o /dev/null \
  -w '%header{docker-content-digest}' -I "$registry/$SHA")
[ "$tagged" = "$DIGEST" ] || { echo "publish: $IMAGE:$SHA is $tagged, not the signed $DIGEST" >&2; exit 1; }
echo "publish: registry.$DOMAIN/$IMAGE:$SHA → $DIGEST"
