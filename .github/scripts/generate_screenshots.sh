#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  generate_screenshots.sh
#
# Description:  Takes the README's screenshots (frontend/screenshots/) of a built image, with the invented devices of
#               frontend/screenshots/demo.sql. They aren't kept in git: .github/workflows/readme-assets.yml uploads them to the
#               `readme-assets` release, which the README links to.
#
# Usage:        .github/scripts/generate_screenshots.sh <image> <directory>      (from the repository root)
#
# Requirements: curl, docker, jq
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${GATE_CACHE_DIR:-${HOME}/.cache/lancensus-gate}"

image="${1:?an image is required}"
out_dir="${2:?a directory is required}"
mkdir -p "${out_dir}"
out_dir="$(realpath "${out_dir}")"
node_image="$(grep -oP '^FROM .*\Knode:\S+' Dockerfile)"
postgres_image="$(grep -oP '^POSTGRES_IMAGE="\K[^"]+' .github/scripts/lint_and_tests.sh)"
playwright_version="$(jq -r '.devDependencies["@playwright/test"]' frontend/package.json)"
playwright_image="mcr.microsoft.com/playwright:v${playwright_version}-noble"
name="lancensus-screenshots-${$}"
subnet="10.213.80"
work_dir="$(mktemp -d)"
host_uid="$(id -u)"
host_gid="$(id -g)"

# shellcheck disable=SC2329  # called by the trap
clean_up() {
    docker rm -fv "${name}" "${name}-db" >/dev/null 2>&1 || true
    docker network rm "${name}" >/dev/null 2>&1 || true
    rm -rf "${work_dir}"
}
trap clean_up EXIT

docker network create --internal --subnet "${subnet}.0/24" "${name}" >/dev/null
docker run -d --name "${name}-db" --network "${name}" --ip "${subnet}.20" --tmpfs /var/lib/postgresql \
    -e POSTGRES_PASSWORD=demo "${postgres_image}" >/dev/null
# It scans once, at the start, and then leaves the invented devices alone
docker run -d --name "${name}" --network "${name}" --ip "${subnet}.10" --read-only --cap-drop ALL --cap-add NET_RAW \
    -e NETWORK_INTERFACES_TO_SCAN=eth0 -e SCAN_INTERVAL=24h -e OWNERS=Alice,Ben -e "ROOMS=Hallway,Landing,Living room,Office" \
    -e "DB_HOST=${subnet}.20" -e DB_NAME=postgres -e DB_USER=postgres -e DB_PASSWORD=demo "${image}" >/dev/null

mkdir -p "${CACHE_DIR}/npm"
cp -R frontend/package.json frontend/package-lock.json frontend/tsconfig.json frontend/playwright.screenshots.config.ts \
    frontend/screenshots "${work_dir}/"
docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -e npm_config_cache=/npm -v "${CACHE_DIR}/npm:/npm" \
    -v "${work_dir}:/work" -w /work "${node_image}" npm ci --ignore-scripts --no-audit --no-fund

last_scan=null
for _ in {1..60}; do
    status="$(curl -fsS --max-time 5 "http://${subnet}.10:8282/api/status" 2>/dev/null || echo '{}')"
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

docker run --rm --init --ipc host --network "${name}" -u "${host_uid}:${host_gid}" -e HOME=/tmp -e "APP_ADDRESS=http://${subnet}.10:8282" \
    -v "${work_dir}:/work:ro" -v "${out_dir}:/out" -w /work "${playwright_image}" npx playwright test --config playwright.screenshots.config.ts
ls -l "${out_dir}"
