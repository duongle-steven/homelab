#!/bin/sh
# Creates one pull-through image cache as a k3d registry, or replaces it when its image or its config (cache.yml) is
# not the wanted one. What it cached is on its own volume, which neither removes.
# Usage: cache.sh <name> <remote url> <host port> <image>
set -eu
name=$1 remote=$2 port=$3 image=$4
config=$(dirname "$0")/cache.yml
container=k3d-$name
in_image=/etc/distribution/config.yml

if docker inspect "$container" >/dev/null 2>&1; then
  # Running: a replacement cut off before its start has the config but not a process that read it
  if [ "$(docker inspect -f '{{.State.Running}}' "$container")" = true ] &&
    [ "$(docker inspect -f '{{.Config.Image}}' "$container" | sed 's|^docker.io/library/||')" = "${image#docker.io/library/}" ] &&
    docker cp "$container:$in_image" - | tar -xO | cmp -s - "$config"; then
    exit 0
  fi
  # Not k3d registry delete, and without -v: the volume stays
  docker rm -f "$container" >/dev/null
fi
k3d registry create "$name" --image "$image" --proxy-remote-url "$remote" --volume "$name:/var/lib/registry" \
  --port "127.0.0.1:$port" --no-help
# Into the container, not a mount: a cache outlives .state, and Docker would mount a missing file as a directory
docker stop "$container" >/dev/null
docker cp -q "$config" "$container:$in_image"
docker start "$container" >/dev/null
