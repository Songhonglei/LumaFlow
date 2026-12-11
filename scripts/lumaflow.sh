#!/usr/bin/env bash
# Build and run the Luma Flow workbench from this checkout.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
source scripts/docker-access.sh

export COMPOSE_FILE=compose.yaml:compose.lumaflow.yaml
action="${1:-up}"
bundle=0
offline=0
bundle_arch=
if [[ -f .lumaflow-image ]]; then
  bundle=1
  packaged_image=$(<.lumaflow-image)
  LUMAFLOW_IMAGE="${LUMAFLOW_IMAGE:-$packaged_image}"
  export LUMAFLOW_IMAGE
  if [[ $# -le 1 && "$action" == up ]]; then
    action=install
  fi
fi

if [[ "$action" == install ]]; then
  case "$#:${2:-}" in
    0:|1:) ;;
    2:--offline) offline=1 ;;
    *) docker_access_fail 'Usage: bash scripts/lumaflow.sh install [--offline]' ;;
  esac
fi

select_docker_access || docker_access_fail 'Docker and Docker Compose must be running and accessible.'

if [[ "$bundle" == 1 && -f .lumaflow-bundle ]]; then
  IFS=' ' read -r bundle_arch platform_id mysql_image mysql_id < .lumaflow-bundle
  [[ "$bundle_arch" == x86_64 || "$bundle_arch" == arm64 ]] ||
    docker_access_fail 'Invalid architecture in installation bundle.'
  if [[ -n "$mysql_image" ]]; then
    export LUMAFLOW_MYSQL_IMAGE="${LUMAFLOW_MYSQL_IMAGE:-$mysql_image}"
  fi
fi

load_packaged_image() {
  local image=$1 expected_id=$2 archive=$3
  local image_id
  [[ "$expected_id" =~ ^sha256:[a-f0-9]{64}$ ]] ||
    docker_access_fail "Invalid image ID in installation bundle: $image"
  image_id=$(docker_access image inspect --format '{{.Id}}' "$image" 2>/dev/null) || image_id=
  if [[ "$image_id" != "$expected_id" ]]; then
    docker_access load -i "$archive"
    image_id=$(docker_access image inspect --format '{{.Id}}' "$image") ||
      docker_access_fail "The bundle did not load the expected image: $image"
    [[ "$image_id" == "$expected_id" ]] ||
      docker_access_fail "Image ID does not match the installation bundle: $image"
  fi
}

prepare_packaged_images() {
  [[ -n "${bundle_arch:-}" ]] || return 0
  local daemon_arch
  daemon_arch=$(docker_access info --format '{{.OSType}}/{{.Architecture}}')
  case "$daemon_arch" in
    linux/amd64|linux/x86_64) daemon_arch=x86_64 ;;
    linux/arm64|linux/aarch64) daemon_arch=arm64 ;;
  esac
  [[ "$daemon_arch" == "$bundle_arch" ]] ||
    docker_access_fail "This package is for Linux $bundle_arch. Docker reports $daemon_arch."
  if [[ "$LUMAFLOW_IMAGE" == "$packaged_image" ]]; then
    load_packaged_image "$packaged_image" "$platform_id" images/platform.tar
  fi
  if [[ -n "$mysql_image" && "$LUMAFLOW_MYSQL_IMAGE" == "$mysql_image" ]]; then
    load_packaged_image "$mysql_image" "$mysql_id" images/mysql.tar
  fi
}

luma_compose() (
  if [[ "${LOOPFORGE_DOCKER_USE_SUDO:-0}" == 1 ]]; then
    # sudo clears environment variables. Keep the bundle pin and build
    # settings in an explicit Compose env file instead of falling back to
    # a differently tagged local image.
    local overrides name value
    overrides=$(mktemp "${TMPDIR:-/tmp}/lumaflow-compose.XXXXXXXX")
    trap 'rm -f -- "$overrides"' EXIT
    for name in LUMAFLOW_IMAGE LUMAFLOW_MYSQL_IMAGE LUMAFLOW_BUILD_CONTEXT LOOPFORGE_COMMIT \
      LOOPFORGE_BUILD_JOBS LUMAFLOW_BUILD_TARGET CODEBUDDY_PACKAGE LUMAFLOW_SANDBOX_ID \
      LUMAFLOW_SUPER_ADMIN LUMAFLOW_DELEGATED_CONNECTION_HOSTS LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION; do
      if [[ "${!name+x}" == x ]]; then
        value="${!name}"
        value="${value//\'/\\\'}"
        printf "%s='%s'\n" "$name" "$value" >> "$overrides"
      fi
    done
    docker_access compose --env-file .env --env-file "$overrides" \
      -f compose.yaml -f compose.lumaflow.yaml --profile platform "$@"
  else
    docker_access compose -f compose.yaml -f compose.lumaflow.yaml --profile platform "$@"
  fi
)

start_luma_stack() {
  if luma_compose up -d "$@" --wait --wait-timeout 180; then
    return 0
  fi
  local mysql health_errors
  mysql=$(luma_compose ps --all --quiet mysql 2>/dev/null) || mysql=
  if [[ -n "$mysql" ]]; then
    health_errors=$(docker_access inspect --format '{{with .State.Health}}{{if ne .Status "healthy"}}{{range .Log}}{{println .Output}}{{end}}{{end}}{{end}}' "$mysql" 2>/dev/null) || health_errors=
    if [[ "$health_errors" == *"ERROR 1045 "* ]]; then
      docker_access_fail 'MySQL rejected the Luma Flow database credentials (1045). Check the Compose project and restore the .env matching the initialized MySQL volume. Keep the existing volume and retry.'
    fi
  fi
  return 1
}

prepare_build_context() {
  # BuildKit only receives source files. Legacy workspace mounts can remain
  # inside this checkout, even when the Docker user cannot read them.
  LUMAFLOW_BUILD_CONTEXT=$(mktemp -d "${TMPDIR:-/tmp}/lumaflow-build.XXXXXXXX")
  export LUMAFLOW_BUILD_CONTEXT
  trap 'rm -rf -- "$LUMAFLOW_BUILD_CONTEXT"' EXIT
  LOOPFORGE_COMMIT=$(git rev-parse HEAD)
  export LOOPFORGE_COMMIT
  python3 - "$LUMAFLOW_BUILD_CONTEXT" <<'PYTHON'
import os
from pathlib import Path
import shutil
import subprocess
import sys

target = Path(sys.argv[1])
files = subprocess.check_output(["git", "ls-files", "--cached", "-z"])
for filename in set(files.split(b"\0")) - {b""}:
    source = Path(os.fsdecode(filename))
    if source.is_symlink() or source.is_file():
        destination = target / source
        destination.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, destination, follow_symlinks=False)
PYTHON
}

if [[ "$action" != install && ( $# -gt 1 || "$action" != up ) ]]; then
  [[ -f .env ]] || docker_access_fail 'Run bash scripts/lumaflow.sh up first.'
  case "$action" in
    reload)
      [[ $# -eq 1 ]] || docker_access_fail 'Usage: bash scripts/lumaflow.sh reload'
      prepare_packaged_images
      start_luma_stack --no-build
      ;;
    build)
      [[ "$bundle" == 0 ]] || docker_access_fail 'This release bundle uses a prebuilt image. Use install or a source checkout.'
      prepare_build_context
      luma_compose "$@"
      ;;
    up)
      shift
      if [[ "$bundle" == 1 ]]; then
        for arg in "$@"; do
          [[ "$arg" != --build ]] || docker_access_fail 'The release bundle cannot build images. Use a source checkout to rebuild.'
        done
        prepare_packaged_images
        luma_compose up --no-build "$@"
      else
        if [[ " $* " != *" --no-build "* ]]; then
          prepare_build_context
        fi
        luma_compose up "$@"
      fi
      ;;
    *) luma_compose "$@" ;;
  esac
  exit
fi

if [[ "$action" == install && ! "${LUMAFLOW_IMAGE:-}" =~ ^[^[:space:]@]+@sha256:[a-f0-9]{64}$ ]]; then
  [[ -n "${bundle_arch:-}" && "$LUMAFLOW_IMAGE" == "$packaged_image" ]] ||
    docker_access_fail 'Install from a release bundle or set LUMAFLOW_IMAGE to a published image digest.'
fi

prepare_packaged_images
COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-lumaflow}" \
  LOOPFORGE_BIND="${LOOPFORGE_BIND:-127.0.0.1}" bash scripts/configure.sh
if [[ "$action" == install ]]; then
  if [[ "$offline" == 0 ]]; then
    if ! luma_compose pull --policy missing mysql platform; then
      docker_access_fail 'Image download failed. Check Docker daemon access to GHCR and Docker Hub, or pre-pull the same image references and run install --offline. See the self-hosting guide.'
    fi
  fi
  # Resolve the references with Compose so overrides in .env are respected.
  # Check both images before starting any containers.
  images=$(luma_compose config --images mysql platform)
  while IFS= read -r image; do
    [[ -z "$image" ]] && continue
    docker_access image inspect "$image" >/dev/null 2>&1 ||
      docker_access_fail "Image is missing locally: $image. Pull this exact reference before running install --offline."
  done <<< "$images"
  start_luma_stack --no-build --pull never
else
  prepare_build_context
  start_luma_stack --build
fi
if [[ "${LUMAFLOW_INSTALL_DEMO:-0}" == 1 ]]; then
  bash scripts/install-schema-extensions.sh
else
  bash scripts/install-schema-extensions.sh --without-demo
fi
luma_compose exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u loopforge loopforge' \
  < migrations/051_lumaflow_work_sandbox.sql

port="$(luma_compose port platform 8080)"
printf 'Luma Flow workbench: http://127.0.0.1:%s/work/\n' "${port##*:}"
