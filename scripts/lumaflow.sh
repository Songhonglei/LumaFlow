#!/usr/bin/env bash
# Build and run the Luma Flow workbench from this checkout.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
source scripts/docker-access.sh

export COMPOSE_FILE=compose.yaml:compose.lumaflow.yaml
select_docker_access || docker_access_fail 'Docker and Docker Compose must be running and accessible.'

luma_compose() {
  docker_access compose -f compose.yaml -f compose.lumaflow.yaml --profile platform "$@"
}

if [[ $# -gt 1 || "${1:-up}" != up ]]; then
  [[ -f .env ]] || docker_access_fail 'Run bash scripts/lumaflow.sh up first.'
  luma_compose "$@"
  exit
fi

COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-lumaflow}" \
  LOOPFORGE_BIND="${LOOPFORGE_BIND:-127.0.0.1}" bash scripts/configure.sh
luma_compose up -d --build --wait --wait-timeout 180
bash scripts/install-schema-extensions.sh

port="$(luma_compose port platform 8080)"
printf 'Luma Flow workbench: http://127.0.0.1:%s/work/\n' "${port##*:}"
