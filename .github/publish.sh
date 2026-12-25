#!/usr/bin/env bash
set -euo pipefail
image=${TAG%:*}
refs=()
for arch in amd64 arm64; do
  tar="$RUNNER_TEMP/images/images-$arch/$NAME.tar"
  digest=$(tar -xOf "$tar" index.json | jq -er '.manifests[0].digest')
  skopeo copy --all --preserve-digests ${SKOPEO_FLAGS:-} "oci-archive:$tar" "docker://$image@$digest"
  refs+=("$image@$digest")
done
annotations=()
while IFS= read -r line; do
  [ -z "$line" ] || annotations+=(--annotation "$line")
done <<<"$ANNOTATIONS"
docker buildx imagetools create "${annotations[@]}" --tag "$TAG" "${refs[@]}"
