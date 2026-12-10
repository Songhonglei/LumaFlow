#!/usr/bin/env bash
set -euo pipefail

version=${1:?Usage: smoke-lumaflow-bundles.sh VERSION ARCH PACKAGE_DIR}
arch=${2:?Expected x86_64 or arm64}
output=$(cd "${3:?Expected a package directory}" && pwd)
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
select_docker_access || docker_access_fail 'Docker is required to test the installers.'
repository=$PWD
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

for edition in minimal standard full; do
  bundle="lumaflow-$version-$edition-linux-$arch"
  tar -xzf "$output/$bundle.tar.gz" -C "$stage"
  (
    cd "$stage/$bundle"
    COMPOSE_PROJECT_NAME="lumaflow-smoke-$edition-$$"
    export COMPOSE_PROJECT_NAME LUMAFLOW_ALLOW_MEMBER_SPACE_CREATION=1 LUMAFLOW_INSTALL_DEMO=0
    trap 'if [[ -f .env ]]; then bash scripts/lumaflow.sh down --volumes; fi' EXIT
    image=$(<.lumaflow-image)
    # Force an import of the bundled tags, even if the daemon built the images.
    if docker_access image inspect "$image" >/dev/null 2>&1; then
      docker_access image rm "$image"
    fi
    if [[ "$edition" == full ]]; then
      read -r _ _ mysql_image _ < .lumaflow-bundle
      if docker_access image inspect "$mysql_image" >/dev/null 2>&1; then
        docker_access image rm "$mysql_image"
      fi
      bash scripts/lumaflow.sh install --offline
    else
      bash scripts/lumaflow.sh install
    fi
    curl --noproxy '*' -fsS http://127.0.0.1:8090/api/health
    demo_rows=$(bash scripts/lumaflow.sh exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u loopforge -NB loopforge' <<'SQL'
SELECT (SELECT COUNT(*) FROM projects WHERE id = 'welcome')
     + (SELECT COUNT(*) FROM workflows WHERE id = 'welcome-workflow');
SQL
    )
    test "$demo_rows" = 0
    workbench=http://127.0.0.1:8090/work
    task_query='?task=smoke-task&space=smoke-space'
    curl --noproxy '*' -fsS "$workbench/$task_query" | grep -F '<title>工作台 · Luma Flow</title>'
    final_url=$(curl --noproxy '*' -fsSL -o /dev/null -w '%{url_effective}' "$workbench$task_query")
    test "$final_url" = "$workbench/$task_query"
    bash scripts/lumaflow.sh exec -T platform sh -eu -c '
      python3 -c "import csv, urllib.request"
      docker --version
      case "$1" in
        minimal)
          if command -v node >/dev/null; then exit 1; fi
          ;;
        standard|full) node --version; docker buildx version ;;
      esac
      if [ "$1" = full ]; then
        codex --version
        dsh --version
        wecom-cli --version
      else
        for cli in codex dsh wecom-cli; do
          if command -v "$cli" >/dev/null; then exit 1; fi
        done
      fi
    ' sh "$edition"
    if [[ "$edition" == standard && "${LUMAFLOW_SMOKE_RUNTIME:-0}" == 1 ]]; then
      python3 "$repository/e2e/lumaflow/runtime.py" prepare \
        --platform http://127.0.0.1:8090 --checkpoint "$stage/checkpoint.json"
      run_id=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["run"])' "$stage/checkpoint.json")
      sandbox_image=$(docker_access inspect --format '{{.Config.Image}}' "agentflow-luma-$run_id-1")
      test "$sandbox_image" = "$image"
      bash scripts/lumaflow.sh stop platform
      bash scripts/lumaflow.sh reload
      python3 "$repository/e2e/lumaflow/runtime.py" resume \
        --platform http://127.0.0.1:8090 --checkpoint "$stage/checkpoint.json"
    fi
    bash scripts/lumaflow.sh install --offline
  )
  rm -rf -- "${stage:?}/${bundle:?}" || as_root rm -rf -- "$stage/$bundle"
done
