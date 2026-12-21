#!/usr/bin/env bash
set -euo pipefail

version=${1:?Usage: build-lumaflow-bundles.sh VERSION ARCH OUTPUT_DIR}
arch=${2:?Expected x86_64 or arm64}
output=${3:?Expected an output directory}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || exit 2
case "$arch" in
  x86_64) platform=linux/amd64 ;;
  arm64) platform=linux/arm64 ;;
  *) exit 2 ;;
esac
mkdir -p "$output"
output=$(cd "$output" && pwd)
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
select_docker_access || docker_access_fail 'Docker is required to build the installers.'
commit=$(git rev-parse HEAD)
mysql_image=${LUMAFLOW_MYSQL_BUILD_IMAGE:-mysql:8.4}
context=$(mktemp -d)
trap 'rm -rf -- "$context"' EXIT
git archive "$commit" | tar -xf - -C "$context"

docker_access pull --platform "$platform" "$mysql_image"
for edition in minimal standard full; do
  image="lumaflow-platform:$version-$edition-$arch"
  docker_access buildx build --load --platform "$platform" --target "$edition" \
    --build-arg LUMAFLOW_BUILD=1 --build-arg "LOOPFORGE_COMMIT=$commit" --build-arg "LOOPFORGE_RELEASE_VERSION=$version" \
    --build-arg "LOOPFORGE_BUILD_JOBS=${LOOPFORGE_BUILD_JOBS:-}" \
    --build-arg "HTTP_PROXY=${http_proxy:-${HTTP_PROXY:-}}" \
    --build-arg "HTTPS_PROXY=${https_proxy:-${HTTPS_PROXY:-}}" \
    --build-arg "NO_PROXY=${no_proxy:-${NO_PROXY:-}}" \
    --label "org.opencontainers.image.revision=$commit" \
    --label "org.opencontainers.image.version=$version" \
    --label "org.opencontainers.image.source=https://github.com/Songhonglei/LumaFlow" \
    --label "io.lumaflow.edition=$edition" \
    -t "$image" "$context"
  bash scripts/package-lumaflow.sh "$version" "$edition" "$arch" "$image" "$output" "$mysql_image"
done
