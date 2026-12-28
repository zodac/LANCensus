#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  lint_and_tests.sh
#
# Description:  The gate: everything that must pass before a release or a dependency update. Each step runs in a Docker
#               image pinned here (or in the script it calls), so the CI and a local run use the same versions;
#               .github/scripts/update_dependency_versions.sh keeps the pins current.
#
#                 workflows  actionlint
#                 shell      ShellCheck
#                 markdown   markdownlint, and the README has what the Docker Hub overview takes from it
#                 compose    the example Compose files in doc/ are valid, with doc/.env.template
#                 go         gofmt, go vet, go test -race with a real PostgreSQL, golangci-lint
#                            with the rules of code-quality-config
#                 frontend   types, ESLint, stylelint and unit tests
#                 network    the scanner's packets, against another container on a Docker network
#                 vuln       govulncheck: known vulnerabilities in the Go code the app really calls, and npm audit of the
#                            packages that are built into the interface
#                 notices    every dependency has a licence file, for the notices made at release
#                 image      hadolint, then build the image, scan it with grype, check its size and start it
#                 browser    the image in a real browser, on a network with no internet access
#
#               The steps are independent, so they all run at the same time. Each one's output is shown when it ends.
#
#               With --quiet, a step that passes is one line, and one that fails shows the end of its log. The full logs are
#               kept in the cache directory until the next quiet run of the same step.
#
# Usage:        .github/scripts/lint_and_tests.sh [--quiet] [step...]      (from the repository root; default: every step)
#
# Requirements: docker with compose, git, and the code-quality-config submodule checked out
# ------------------------------------------------------------------------------
set -euo pipefail

GO_IMAGE="golang:1.27.5-trixie"
GOLANGCI_LINT_IMAGE="golangci/golangci-lint:v2.16.0"
GOVULNCHECK_VERSION="v1.11.0"
POSTGRES_IMAGE="postgres:19.0-alpine"
GRYPE_IMAGE="anchore/grype:v0.124.0"

GOLANGCI_LINT_CONFIG="code-quality-config/go/.golangci.yml"
SCRIPTS_DIR=".github/scripts"
RUNTIME_IMAGE="lancensus:gate"
CACHE_DIR="${GATE_CACHE_DIR:-${HOME}/.cache/lancensus-gate}"
QUIET_LINES=40 # of a failed step's log
ALL_STEPS=(workflows shell markdown compose go frontend network vuln notices image browser)

host_uid="$(id -u)"
host_gid="$(id -g)"

GO_DOCKER_ARGS=() # more options for in_go_image

# Runs a command in backend/, as the current user, with Go's caches kept between runs, and the build tag of the Dockerfile
in_go_image() {
    local image="${1}"
    shift
    mkdir -p "${CACHE_DIR}"
    docker run --rm -u "${host_uid}:${host_gid}" "${GO_DOCKER_ARGS[@]}" \
        -e HOME=/cache -e GOPATH=/cache/go -e GOCACHE=/cache/go-build -e GOLANGCI_LINT_CACHE=/cache/golangci-lint \
        -e GOFLAGS="-buildvcs=false -tags=nopgxregisterdefaulttypes" \
        -v "${CACHE_DIR}:/cache" -v "${PWD}/backend:/src" -w /src "${image}" "${@}"
}

step_go() {
    if [[ ! -f "${GOLANGCI_LINT_CONFIG}" ]]; then
        echo "❌ ${GOLANGCI_LINT_CONFIG} is missing: run \`git submodule update --init\`" >&2
        exit 1
    fi
    # The tests share the database's network, so it is at 127.0.0.1 to them and nothing is published
    local database="lancensus-gate-db-${$}"
    # shellcheck disable=SC2064  # expanded now, as the variable is gone by the time the trap runs
    trap "docker rm -fv '${database}' >/dev/null 2>&1 || true" EXIT
    docker run -d --rm --name "${database}" --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=gate "${POSTGRES_IMAGE}" >/dev/null
    # Over TCP, as PostgreSQL first starts without it to set itself up
    local ready=false
    for _ in {1..60}; do
        if docker exec "${database}" pg_isready --quiet --host 127.0.0.1; then
            ready=true
            break
        fi
        sleep 0.5
    done
    if [[ "${ready}" != true ]]; then
        echo "❌ PostgreSQL didn't start" >&2
        exit 1
    fi
    GO_DOCKER_ARGS=(--network "container:${database}" -e "TEST_PG_CONNECT=postgres://postgres:gate@127.0.0.1:5432/postgres")
    # shellcheck disable=SC2016  # expanded by the container's shell
    in_go_image "${GO_IMAGE}" bash -euc '
        unformatted="$(gofmt -l .)"
        if [ -n "${unformatted}" ]; then echo "Not gofmt-ed:"; echo "${unformatted}"; exit 1; fi
        go mod tidy -diff
        go vet ./...
        go test -race -count=1 ./...'  # -count=1: never a cached result, as the database is outside the cache
    GO_DOCKER_ARGS=(-v "${PWD}/${GOLANGCI_LINT_CONFIG}:/golangci.yml:ro")
    in_go_image "${GOLANGCI_LINT_IMAGE}" golangci-lint run --config /golangci.yml ./...
}

step_network() {
    local name="lancensus-gate-network-${$}" subnet="10.213.78"
    # shellcheck disable=SC2064  # expanded now, as the variable is gone by the time the trap runs
    trap "docker rm -fv '${name}' >/dev/null 2>&1 || true; docker network rm '${name}' >/dev/null 2>&1 || true" EXIT
    in_go_image "${GO_IMAGE}" go test -c -o /cache/arp.test ./internal/arp
    docker network create --subnet "${subnet}.0/24" "${name}" >/dev/null
    docker run -d --name "${name}" --network "${name}" --ip "${subnet}.20" "${POSTGRES_IMAGE}" sleep 120 >/dev/null
    # As root, as only then does Docker's NET_RAW reach a program without a file capability
    docker run --rm --network "${name}" --cap-drop ALL --cap-add NET_RAW -e "TEST_NEIGHBOUR=${subnet}.20" \
        -v "${CACHE_DIR}/arp.test:/arp.test:ro" "${GO_IMAGE}" /arp.test -test.run TestRealNetwork -test.v
}

step_vuln() {
    in_go_image "${GO_IMAGE}" go run "golang.org/x/vuln/cmd/govulncheck@${GOVULNCHECK_VERSION}" ./...
    local node_image
    node_image="$(grep -oP '^FROM .*\Knode:\S+' Dockerfile)"
    docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -v "${PWD}/frontend:/src:ro" -w /src "${node_image}" npm audit --omit=dev
}

step_frontend() {
    "${SCRIPTS_DIR}/lint_frontend.sh"
}

step_browser() {
    # Its own tag, as the image step may run at the same time. Whichever comes second takes the layers of the first
    docker build --quiet -t "${RUNTIME_IMAGE}-browser" .
    "${SCRIPTS_DIR}/test_browser.sh" "${RUNTIME_IMAGE}-browser"
}

step_notices() {
    "${SCRIPTS_DIR}/generate_notices.sh" --check
}

step_image() {
    local docker_gid
    docker_gid="$(stat -c %g /var/run/docker.sock)"
    "${SCRIPTS_DIR}/lint_dockerfiles.sh"
    docker build -t "${RUNTIME_IMAGE}" .
    "${SCRIPTS_DIR}/test_image.sh" "${RUNTIME_IMAGE}"
    mkdir -p "${CACHE_DIR}/grype"
    docker run --rm -u "${host_uid}:${host_gid}" --group-add "${docker_gid}" \
        --tmpfs /tmp:mode=1777 -e GRYPE_DB_CACHE_DIR=/grype-db -e HOME=/tmp \
        -v /var/run/docker.sock:/var/run/docker.sock:ro -v "${CACHE_DIR}/grype:/grype-db" -v "${PWD}:/repo:ro" -w /repo \
        "${GRYPE_IMAGE}" -c code-quality-config/docker/.grype.yaml "docker:${RUNTIME_IMAGE}"
}

step_compose() {
    local file
    for file in doc/docker-compose-example.yml doc/docker-compose-example-full.yml; do
        POSTGRES_PASSWORD=gate docker compose --file "${file}" --env-file doc/.env.template config --quiet || return 1
    done
}

step_shell() {
    "${SCRIPTS_DIR}/lint_shell_scripts.sh"
}

step_markdown() {
    "${SCRIPTS_DIR}/generate_docker_hub_overview.sh" >/dev/null && "${SCRIPTS_DIR}/lint_markdown.sh"
}

step_workflows() {
    "${SCRIPTS_DIR}/lint_workflows.sh"
}

quiet=false
if [[ "${1:-}" == "--quiet" ]]; then
    quiet=true
    shift
fi

steps=("${@}")
[[ "${#steps[@]}" -gt 0 ]] || steps=("${ALL_STEPS[@]}")
for step in "${steps[@]}"; do
    if [[ " ${ALL_STEPS[*]} " != *" ${step} "* ]]; then
        echo "❌ Unknown step '${step}' (the steps are: ${ALL_STEPS[*]})" >&2
        exit 1
    fi
done

if [[ "${#steps[@]}" -eq 1 && "${quiet}" == false ]]; then
    echo "── ${steps[0]} ──"
    "step_${steps[0]}"
    echo "✅ ${steps[0]}"
    exit 0
fi

# Each step runs in its own shell, so `set -e` stops it at its first failure while the others still finish
if [[ "${quiet}" == true ]]; then
    log_dir="${CACHE_DIR}/logs"
    mkdir -p "${log_dir}"
else
    log_dir="$(mktemp -d)"
    trap 'rm -rf "${log_dir}"' EXIT
fi
declare -A step_of
for step in "${steps[@]}"; do
    "${0}" "${step}" > "${log_dir}/${step}" 2>&1 &
    step_of["${!}"]="${step}"
done

failed=()
while [[ "${#step_of[@]}" -gt 0 ]]; do
    finished=""
    result=0
    wait -n -p finished "${!step_of[@]}" || result="${?}"
    step="${step_of[${finished}]}"
    unset "step_of[${finished}]"
    if [[ "${quiet}" == false ]]; then
        cat "${log_dir}/${step}"
    elif [[ "${result}" -eq 0 ]]; then
        echo "✅ ${step}"
    else
        echo "── ${step}: the last ${QUIET_LINES} lines of ${log_dir}/${step} ──"
        tail -n "${QUIET_LINES}" "${log_dir}/${step}"
    fi
    if [[ "${result}" -ne 0 ]]; then
        echo "❌ ${step}"
        failed+=("${step}")
    fi
done
if [[ "${#failed[@]}" -gt 0 ]]; then
    echo "❌ Failed: ${failed[*]}" >&2
    exit 1
fi
echo "✅ All steps passed: ${steps[*]}"
