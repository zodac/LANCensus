#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  test_image.sh
#
# Description:  Checks a built image: that it keeps to the size limits of .claude/spec/core.md, and that it starts the way
#               doc/docker-compose-example-full.yml runs it (non-root, read-only, no new privileges, no capability but NET_RAW), becomes healthy on the
#               port it is given, finds another container by scanning, serves the interface, and notices when that one leaves.
#
# Usage:        .github/scripts/test_image.sh <image>      (from the repository root)
#
# Requirements: curl, docker, jq
# ------------------------------------------------------------------------------
set -euo pipefail

MAX_PROGRAM_BYTES=15000000
MAX_IMAGE_BYTES=25000000
MAX_GO_MODULES=15

image="${1:?an image is required}"
go_image="$(grep -oP '^GO_IMAGE="\K[^"]+' .github/scripts/lint_and_tests.sh)"
postgres_image="$(grep -oP '^POSTGRES_IMAGE="\K[^"]+' .github/scripts/lint_and_tests.sh)"
name="lancensus-gate-image-${$}"
work_dir="$(mktemp -d)"
subnet="10.213.77"
port=6100 # not the default, so that this also tests PORT

# shellcheck disable=SC2329  # called by the trap
clean_up() {
    docker rm -fv "${name}" "${name}-db" "${name}-neighbour" >/dev/null 2>&1 || true
    docker network rm "${name}" >/dev/null 2>&1 || true
    rm -rf "${work_dir}"
}
trap clean_up EXIT

fail() {
    echo "❌ ${*}" >&2
    exit 1
}

check_limit() { # what, value, limit
    echo "${1}: ${2} (limit ${3})"
    [[ "${2}" -le "${3}" ]] || fail "${1} is over its limit in .claude/spec/core.md"
}

# Unpacked, unlike the size `docker images` gives, which some versions of Docker report compressed
docker create --name "${name}" "${image}" >/dev/null
docker export --output "${work_dir}/image.tar" "${name}"
docker rm "${name}" >/dev/null
tar -xf "${work_dir}/image.tar" -C "${work_dir}" lancensus
modules="$(docker run --rm -v "${work_dir}/lancensus:/lancensus:ro" "${go_image}" go version -m /lancensus)"
module_count="$(grep -cP '^\tdep\t' <<< "${modules}" || true)"
program_bytes="$(stat -c %s "${work_dir}/lancensus")"
image_bytes="$(stat -c %s "${work_dir}/image.tar")"
check_limit "Program, bytes" "${program_bytes}" "${MAX_PROGRAM_BYTES}"
check_limit "Image, bytes unpacked" "${image_bytes}" "${MAX_IMAGE_BYTES}"
check_limit "Third-party Go modules" "${module_count}" "${MAX_GO_MODULES}"

run_app() { docker run --name "${name}" --read-only --cap-drop ALL --cap-add NET_RAW --security-opt no-new-privileges=true "${@}"; }

# With no settings it must stop, and say why
run_app -d "${image}" >/dev/null
exit_code="$(timeout 20 docker wait "${name}")" || fail "It started without DB_PASSWORD"
output="$(docker logs "${name}" 2>&1)"
[[ "${exit_code}" == "1" ]] || fail "Exit code ${exit_code} without DB_PASSWORD"
[[ "${output}" == *"DB_PASSWORD is required"* ]] || fail "Unclear error without DB_PASSWORD: ${output}"
docker rm "${name}" >/dev/null

# The app starts before the database, so its waiting is tested too
docker network create --subnet "${subnet}.0/24" "${name}" >/dev/null
docker run -d --init --name "${name}-neighbour" --network "${name}" --ip "${subnet}.20" "${postgres_image}" sleep 300 >/dev/null
run_app -d --network "${name}" --ip "${subnet}.10" -e "PORT=${port}" -e SCAN_INTERVAL=1s -e "APP_TITLE=Tom & Jerry" -e OFFLINE_AFTER_MISSED_SCANS=2 -e "DB_HOST=${name}-db" -e DB_NAME=postgres -e DB_USER=postgres -e DB_PASSWORD=gate "${image}" >/dev/null
docker run -d --name "${name}-db" --network "${name}" --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=gate "${postgres_image}" >/dev/null
health=""
for _ in {1..60}; do
    health="$(docker inspect --format '{{.State.Status}} {{.State.Health.Status}}' "${name}")"
    [[ "${health}" == "running starting" ]] || break
    sleep 1
done
if [[ "${health}" != "running healthy" ]]; then
    docker logs "${name}" >&2
    fail "It isn't healthy: ${health}"
fi

pid="$(docker inspect --format '{{.State.Pid}}' "${name}")"
status="$(< "/proc/${pid}/status")"
uid="$(awk '$1 == "Uid:" { print $3 }' <<< "${status}")"
capabilities="$(awk '$1 == "CapEff:" { print $2 }' <<< "${status}")"
[[ "${uid}" == "10001" ]] || fail "It runs as user ${uid}, not 10001"
[[ "${capabilities}" == "0000000000002000" ]] || fail "Its capabilities are ${capabilities}, not NET_RAW alone"

# Waits until the neighbour has a status in the API
expect_neighbour() {
    local devices found=""
    for _ in {1..40}; do
        devices="$(curl -fsS --max-time 5 "http://${subnet}.10:${port}/api/devices")"
        found="$(jq -r --arg ip "${subnet}.20" '.[] | select(.ip == $ip) | .status' <<< "${devices}")"
        [[ "${found}" != "${1}" ]] || return 0
        sleep 1
    done
    docker logs "${name}" >&2
    fail "The neighbour is '${found}', not ${1}"
}
expect_neighbour online
page="$(curl -fsS --max-time 5 "http://${subnet}.10:${port}/")"
[[ "${page}" == *'<script type="module"'* ]] || fail "The interface isn't in the image"
[[ "${page}" == *"<title>Tom &amp; Jerry</title>"* ]] || fail "The page doesn't have APP_TITLE"
docker stop --timeout 1 "${name}-neighbour" >/dev/null
expect_neighbour offline

docker stop --timeout 10 "${name}" >/dev/null
exit_code="$(docker inspect --format '{{.State.ExitCode}}' "${name}")"
[[ "${exit_code}" == "0" ]] || fail "It stopped with exit code ${exit_code}"
echo "✅ ${image} starts, is healthy, runs as user ${uid} with only NET_RAW, uses PORT, finds devices, notices one leaving, and stops cleanly"
