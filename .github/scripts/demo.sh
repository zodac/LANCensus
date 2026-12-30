#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  demo.sh
#
# Description:  Runs a built image with the invented devices of frontend/screenshots/demo.sql, on a Docker network without
#               internet access, to look at a change or take the README's screenshots.
#
# Usage:        .github/scripts/demo.sh start <image> [option of docker run...]      (from the repository root)
#               .github/scripts/demo.sh browse <directory> <script.mjs>      (runs the directory's script with Playwright)
#               .github/scripts/demo.sh stop
#
# Requirements: curl, docker, jq
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${GATE_CACHE_DIR:-${HOME}/.cache/lancensus-gate}"

name="lancensus-demo"
subnet="10.213.82"
address="http://${subnet}.10:8282"

stop() {
    docker rm -fv "${name}" "${name}-db" >/dev/null 2>&1 || true
    docker network rm "${name}" >/dev/null 2>&1 || true
}

start() {
    local image="${1:?an image is required}" postgres_image last_scan=null status
    shift
    postgres_image="$(grep -oP '^POSTGRES_IMAGE="\K[^"]+' .github/scripts/lint_and_tests.sh)"

    stop
    docker network create --internal --subnet "${subnet}.0/24" "${name}" >/dev/null
    docker run -d --name "${name}-db" --network "${name}" --ip "${subnet}.20" --tmpfs /var/lib/postgresql \
        -e POSTGRES_PASSWORD=demo "${postgres_image}" >/dev/null
    # It scans once, at the start, and then leaves the invented devices alone
    docker run -d --name "${name}" --network "${name}" --ip "${subnet}.10" --read-only --cap-drop ALL --cap-add NET_RAW \
        -e NETWORK_INTERFACES_TO_SCAN=eth0 -e SCAN_INTERVAL=24h -e OWNERS=Alice,Ben -e "ROOMS=Hallway,Landing,Living room,Office" \
        -e "DB_HOST=${subnet}.20" -e DB_NAME=postgres -e DB_USER=postgres -e DB_PASSWORD=demo "${@}" "${image}" >/dev/null

    for _ in {1..60}; do
        status="$(curl -fsS --max-time 5 "${address}/api/status" 2>/dev/null || echo '{}')"
        last_scan="$(jq -r '.lastScan' <<< "${status}")"
        [[ "${last_scan}" == "null" ]] || break
        sleep 1
    done
    if [[ "${last_scan}" == "null" ]]; then
        docker logs "${name}" >&2
        echo "❌ The app didn't scan" >&2
        exit 1
    fi
    docker exec -i "${name}-db" psql -U postgres --quiet -v ON_ERROR_STOP=1 < frontend/screenshots/demo.sql
    echo "${address}"
}

browse() {
    local directory="${1:?a directory is required}" script="${2:?a script is required}"
    local node_image playwright_version packages="${CACHE_DIR}/demo" host_uid host_gid
    directory="$(realpath "${directory}")"
    node_image="$(grep -oP '^FROM .*\Knode:\S+' Dockerfile)"
    playwright_version="$(jq -r '.devDependencies["@playwright/test"]' frontend/package.json)"
    host_uid="$(id -u)"
    host_gid="$(id -g)"

    # Playwright's own package, which is installed again only when a version changes
    mkdir -p "${CACHE_DIR}/npm" "${packages}/run"
    if ! cmp -s frontend/package-lock.json "${packages}/installed.json"; then
        cp frontend/package.json frontend/package-lock.json "${packages}/"
        docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -e npm_config_cache=/npm -v "${CACHE_DIR}/npm:/npm" \
            -v "${packages}:/work" -w /work "${node_image}" npm ci --ignore-scripts --no-audit --no-fund >&2
        cp frontend/package-lock.json "${packages}/installed.json"
    fi
    docker run --rm --init --ipc host --network "${name}" -u "${host_uid}:${host_gid}" -e HOME=/tmp -e "APP_ADDRESS=${address}" \
        -v "${packages}:/work:ro" -v "${directory}:/work/run" -w /work/run "mcr.microsoft.com/playwright:v${playwright_version}-noble" \
        node "${script}"
}

case "${1:-}" in
    start | browse | stop) "${@}" ;;
    *)
        echo "Usage: ${0} start <image> [option of docker run...] | browse <directory> <script.mjs> | stop" >&2
        exit 2
        ;;
esac
