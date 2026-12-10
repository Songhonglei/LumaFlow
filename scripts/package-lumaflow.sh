#!/usr/bin/env bash
set -euo pipefail

version=${1:?Usage: package-lumaflow.sh VERSION EDITION ARCH PLATFORM_IMAGE OUTPUT_DIR [MYSQL_IMAGE]}
edition=${2:?Expected minimal, standard or full}
arch=${3:?Expected x86_64 or arm64}
platform_image=${4:?Expected a local platform image}
output=${5:?Expected an output directory}
mysql_source=${6:-mysql:8.4}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || exit 2
case "$arch" in
  x86_64) platform=linux/amd64 ;;
  arm64) platform=linux/arm64 ;;
  *) exit 2 ;;
esac
case "$edition" in
  minimal) description='Business workbench, workflows, approvals, and Python scripts.' ;;
  standard) description='Minimal plus Node.js and tools for custom execution environments.' ;;
  full) description='Standard plus Codex, DeepSeek Harness, WeCom CLI, and MySQL 8.4 for offline installation.' ;;
  *) exit 2 ;;
esac
mkdir -p "$output"
output=$(cd "$output" && pwd)
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
select_docker_access || docker_access_fail 'Docker is required to package the installer.'

commit=$(git rev-parse HEAD)
source_date=$(git show -s --format=%ct "$commit")
bundle="lumaflow-$version-$edition-linux-$arch"
packaged_image="lumaflow-platform:$version-$edition-$arch"
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

inspect_image() {
  docker_access image inspect --platform "$platform" --format "$1" "$2"
}

actual_source=$(inspect_image '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$platform_image")
actual_version=$(inspect_image '{{index .Config.Labels "org.opencontainers.image.version"}}' "$platform_image")
actual_edition=$(inspect_image '{{index .Config.Labels "io.lumaflow.edition"}}' "$platform_image")
[[ "$actual_source" == "$commit" && "$actual_version" == "$version" && "$actual_edition" == "$edition" ]] ||
  docker_access_fail 'The image source, version or edition does not match this package.'

git archive --format=tar --prefix="$bundle/" "$commit" \
  compose.yaml compose.lumaflow.yaml LICENSE THIRD_PARTY_NOTICES.md migrations \
  scripts/lumaflow.sh scripts/configure.sh scripts/docker-access.sh \
  scripts/install-schema-extensions.sh scripts/install-observability-schema.sh \
  e2e/lumaflow/sample-balances.csv | tar -xf - -C "$stage"
root="$stage/$bundle"
mkdir "$root/images"
if [[ "$platform_image" != "$packaged_image" ]]; then
  docker_access tag "$platform_image" "$packaged_image"
fi
platform_id=$(inspect_image '{{.Id}}' "$packaged_image")
docker_access image save --platform "$platform" "$packaged_image" > "$root/images/platform.tar"
printf '%s\n' "$packaged_image" > "$root/.lumaflow-image"
printf '%s %s' "$arch" "$platform_id" > "$root/.lumaflow-bundle"

if [[ "$edition" == full ]]; then
  mysql_image="lumaflow-mysql:$version-$arch"
  docker_access tag "$mysql_source" "$mysql_image"
  mysql_id=$(inspect_image '{{.Id}}' "$mysql_image")
  docker_access image save --platform "$platform" "$mysql_image" > "$root/images/mysql.tar"
  printf ' %s %s' "$mysql_image" "$mysql_id" >> "$root/.lumaflow-bundle"
fi
printf '\n' >> "$root/.lumaflow-bundle"

{
  printf '# Luma Flow %s · %s · Linux %s\n\n%s\n\n' "$version" "$edition" "$arch" "$description"
  printf "Source commit: \`%s\`\n\n" "$commit"
  printf 'Requires Linux %s, Docker Engine 29 with the containerd image store, Docker Compose v2, and Python 3.\n\n' "$arch"
  if [[ "$edition" == full ]]; then
    printf "Install from the bundled images with \`bash scripts/lumaflow.sh install --offline\`.\n\n"
  else
    printf "Run \`bash scripts/lumaflow.sh install\`. Docker pulls MySQL 8.4 on first installation if needed.\n\n"
  fi
  printf 'The installer applies the Luma Flow Compose configuration and database setup. The base Compose file starts LoopForge without the Luma Flow workbench.\n\n'
  printf 'Set LUMAFLOW_INSTALL_DEMO=1 before running the installer to add the optional LoopForge welcome project and workflow.\n\n'
  printf 'Open [the workbench](http://127.0.0.1:8090/work/) after startup.\n'
} > "$root/README.md"

checksum_file="$bundle.tar.gz"
tar -C "$stage" --sort=name --mtime="@$source_date" --owner=0 --group=0 --numeric-owner -cf - "$bundle" |
  gzip -1 -n > "$stage/$checksum_file"
mv "$stage/$checksum_file" "$output/$checksum_file"
(cd "$output" && sha256sum "$checksum_file")
