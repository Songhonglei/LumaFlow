#!/usr/bin/env bash
# Build and run the Luma Flow workbench from this checkout.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
source scripts/docker-access.sh

export COMPOSE_FILE=compose.yaml:compose.lumaflow.yaml
action="${1:-up}"
if [[ -f .lumaflow-image ]]; then
  LUMAFLOW_IMAGE="${LUMAFLOW_IMAGE:-$(<.lumaflow-image)}"
  export LUMAFLOW_IMAGE
  if [[ $# -le 1 && "$action" == up ]]; then
    action=install
  fi
fi

select_docker_access || docker_access_fail 'Docker and Docker Compose must be running and accessible.'

luma_compose() {
  docker_access compose -f compose.yaml -f compose.lumaflow.yaml --profile platform "$@"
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

if [[ $# -gt 1 || ( "$action" != up && "$action" != install ) ]]; then
  [[ -f .env ]] || docker_access_fail 'Run bash scripts/lumaflow.sh up first.'
  case "$1" in
    reload)
      [[ $# -eq 1 ]] || docker_access_fail 'Usage: bash scripts/lumaflow.sh reload'
      luma_compose up -d --no-build --wait --wait-timeout 180
      ;;
    build)
      prepare_build_context
      luma_compose "$@"
      ;;
    up)
      if [[ " $* " != *" --no-build "* ]]; then
        prepare_build_context
      fi
      luma_compose "$@"
      ;;
    *) luma_compose "$@" ;;
  esac
  exit
fi

if [[ "$action" == install && ! "${LUMAFLOW_IMAGE:-}" =~ ^[^[:space:]@]+@sha256:[a-f0-9]{64}$ ]]; then
  docker_access_fail 'Install from a release bundle or set LUMAFLOW_IMAGE to a published image digest.'
fi

COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-lumaflow}" \
  LOOPFORGE_BIND="${LOOPFORGE_BIND:-127.0.0.1}" bash scripts/configure.sh
if [[ "$action" == install ]]; then
  luma_compose pull platform
  luma_compose up -d --no-build --wait --wait-timeout 180
else
  prepare_build_context
  luma_compose up -d --build --wait --wait-timeout 180
fi
bash scripts/install-schema-extensions.sh

port="$(luma_compose port platform 8080)"
printf 'Luma Flow workbench: http://127.0.0.1:%s/work/\n' "${port##*:}"
