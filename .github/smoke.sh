#!/bin/sh
# Starts the images traefik-manager and traefik-manager-oauth as example/ does,
# and waits until both say they are healthy.
set -eu
dir=$(mktemp -d)
chmod 777 "$dir"
trap 'docker rm -f smoke-manager smoke-oauth >/dev/null 2>&1 || true' EXIT

docker run -d --name smoke-manager --read-only --cap-drop ALL -v "$dir:/dynamic" -v /data \
  -e PUBLIC_URL=https://traefik.example.com --health-interval 1s traefik-manager >/dev/null
docker run -d --name smoke-oauth --read-only --cap-drop ALL --health-interval 1s traefik-manager-oauth >/dev/null

for name in smoke-manager smoke-oauth; do
  tries=0
  until [ "$(docker inspect -f '{{.State.Health.Status}}' "$name")" = healthy ]; do
    tries=$((tries + 1))
    if [ "$tries" -gt 30 ]; then
      echo "$name did not become healthy"
      docker logs "$name"
      exit 1
    fi
    sleep 1
  done
  docker logs "$name"
done
