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
playwright_version="$(jq -r '.devDependencies["@playwright/test"]' frontend/package.json)"
playwright_image="mcr.microsoft.com/playwright:v${playwright_version}-noble"
work_dir="$(mktemp -d)"
host_uid="$(id -u)"
host_gid="$(id -g)"

# shellcheck disable=SC2329  # called by the trap
clean_up() {
    .github/scripts/demo.sh stop
    rm -rf "${work_dir}"
}
trap clean_up EXIT

address="$(.github/scripts/demo.sh start "${image}")"

mkdir -p "${CACHE_DIR}/npm"
cp -R frontend/package.json frontend/package-lock.json frontend/tsconfig.json frontend/playwright.screenshots.config.ts \
    frontend/screenshots "${work_dir}/"
docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -e npm_config_cache=/npm -v "${CACHE_DIR}/npm:/npm" \
    -v "${work_dir}:/work" -w /work "${node_image}" npm ci --ignore-scripts --no-audit --no-fund

docker run --rm --init --ipc host --network lancensus-demo -u "${host_uid}:${host_gid}" -e HOME=/tmp -e "APP_ADDRESS=${address}" \
    -v "${work_dir}:/work:ro" -v "${out_dir}:/out" -w /work "${playwright_image}" npx playwright test --config playwright.screenshots.config.ts
ls -l "${out_dir}"
