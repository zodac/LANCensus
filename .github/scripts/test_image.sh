#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  test_image.sh
#
# Description:  Checks a built image: that it keeps to the size limits of docs/SPEC.md, and that it starts the way
#               docker-compose.yml runs it (non-root, read-only, no capability but NET_RAW) and becomes healthy.
#
# Usage:        .github/scripts/test_image.sh <image>      (from the repository root)
#
# Requirements: docker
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

# shellcheck disable=SC2329  # called by the trap
clean_up() {
    docker rm -f "${name}" "${name}-db" >/dev/null 2>&1 || true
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
    [[ "${2}" -le "${3}" ]] || fail "${1} is over its limit in docs/SPEC.md"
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

run_app() { docker run --name "${name}" --read-only --cap-drop ALL --cap-add NET_RAW "${@}"; }

# With no settings it must stop, and say why
run_app -d "${image}" >/dev/null
exit_code="$(timeout 20 docker wait "${name}")" || fail "It started without PG_CONNECT"
output="$(docker logs "${name}" 2>&1)"
[[ "${exit_code}" == "1" ]] || fail "Exit code ${exit_code} without PG_CONNECT"
[[ "${output}" == *"PG_CONNECT is required"* ]] || fail "Unclear error without PG_CONNECT: ${output}"
docker rm "${name}" >/dev/null

# The app starts before the database, so its waiting is tested too
docker network create "${name}" >/dev/null
run_app -d --network "${name}" -e "PG_CONNECT=postgres://postgres:gate@${name}-db:5432/postgres" "${image}" >/dev/null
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

docker stop --timeout 10 "${name}" >/dev/null
exit_code="$(docker inspect --format '{{.State.ExitCode}}' "${name}")"
[[ "${exit_code}" == "0" ]] || fail "It stopped with exit code ${exit_code}"
echo "✅ ${image} starts, is healthy, runs as user ${uid} with only NET_RAW, and stops cleanly"
