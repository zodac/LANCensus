#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  test_browser.sh
#
# Description:  Tests a built image in a real browser (frontend/browser/). Everything runs on a Docker network without
#               internet access, which proves that the app needs none. Two containers on it stand for the Wi-Fi and the
#               Ethernet of one laptop, for the app to find.
#
# Usage:        .github/scripts/test_browser.sh <image>      (from the repository root)
#
# Requirements: docker, jq
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${GATE_CACHE_DIR:-${HOME}/.cache/lancensus-gate}"

image="${1:?an image is required}"
node_image="$(grep -oP '^FROM .*\Knode:\S+' Dockerfile)"
postgres_image="$(grep -oP '^POSTGRES_IMAGE="\K[^"]+' .github/scripts/lint_and_tests.sh)"
# The image with the browsers that belong to the version in package.json
playwright_version="$(jq -r '.devDependencies["@playwright/test"]' frontend/package.json)"
playwright_image="mcr.microsoft.com/playwright:v${playwright_version}-noble"
name="lancensus-gate-browser-${$}"
subnet="10.213.79"
work_dir="$(mktemp -d)"
host_uid="$(id -u)"
host_gid="$(id -g)"

# shellcheck disable=SC2329  # called by the trap
clean_up() {
    docker rm -fv "${name}" "${name}-wifi" "${name}-cable" >/dev/null 2>&1 || true
    docker network rm "${name}" >/dev/null 2>&1 || true
    rm -rf "${work_dir}"
}
trap clean_up EXIT

docker network create --internal --subnet "${subnet}.0/24" "${name}" >/dev/null
# One of the two is also the app's database, and its port is the one that the port scan finds
docker run -d --name "${name}-wifi" --network "${name}" --ip "${subnet}.20" --tmpfs /var/lib/postgresql \
    -e POSTGRES_PASSWORD=gate "${postgres_image}" >/dev/null
docker run -d --init --name "${name}-cable" --network "${name}" --ip "${subnet}.21" "${postgres_image}" sleep 600 >/dev/null
docker run -d --name "${name}" --network "${name}" --ip "${subnet}.10" --read-only --cap-drop ALL --cap-add NET_RAW \
    -e NETWORK_INTERFACES_TO_SCAN=eth0 -e SCAN_INTERVAL=5s -e "APP_TITLE=Tom & Jerry" -e "DB_HOST=${subnet}.20" -e DB_NAME=postgres -e DB_USER=postgres -e DB_PASSWORD=gate "${image}" >/dev/null

# The tests' own packages, installed before the network without internet
mkdir -p "${CACHE_DIR}/npm"
cp -R frontend/package.json frontend/package-lock.json frontend/tsconfig.json frontend/playwright.config.ts frontend/browser "${work_dir}/"
docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -e npm_config_cache=/npm -v "${CACHE_DIR}/npm:/npm" \
    -v "${work_dir}:/work" -w /work "${node_image}" npm ci --ignore-scripts --no-audit --no-fund

health=""
for _ in {1..60}; do
    health="$(docker inspect --format '{{.State.Status}} {{.State.Health.Status}}' "${name}")"
    [[ "${health}" == "running starting" ]] || break
    sleep 1
done
if [[ "${health}" != "running healthy" ]]; then
    docker logs "${name}" >&2
    echo "❌ The app isn't healthy: ${health}" >&2
    exit 1
fi

if ! docker run --rm --init --ipc host --network "${name}" --ip "${subnet}.30" -u "${host_uid}:${host_gid}" -e HOME=/tmp \
    -e "APP_ADDRESS=http://${subnet}.10:8282" -e "WIFI_IP=${subnet}.20" -e "CABLE_IP=${subnet}.21" \
    -v "${work_dir}:/work:ro" -w /work "${playwright_image}" npx playwright test; then
    docker logs --tail 50 "${name}" >&2
    exit 1
fi
