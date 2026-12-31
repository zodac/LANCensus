# shellcheck shell=bash
# shellcheck disable=SC2034,SC2154  # DOCKER_ARGS is used by run_image; GO_IMAGE, POSTGRES_IMAGE, HOST_USER and GO_FLAGS are set elsewhere
#
# The tests of the Go code. Its lint is a shared step.
source .github/scripts/images.sh

add_step go:test "go test -race, with a real PostgreSQL" 'backend/*'
add_step network "The scanner's packets, against another container on a Docker network" 'backend/*'

# Sets DOCKER_ARGS to run Go in backend/, with its caches kept between runs
use_go() {
    local cache
    cache="$(cache_dir go)"
    DOCKER_ARGS=(-u "${HOST_USER}" -e HOME=/cache -e GOPATH=/cache/go -e GOCACHE=/cache/go-build -e "GOFLAGS=-buildvcs=false ${GO_FLAGS}"
        -v "${cache}:/cache" -w /repo/backend)
}

step_go_test() {
    local -a DOCKER_ARGS=()
    # The tests share the database's network, so it is at 127.0.0.1 to them and nothing is published
    local database="lancensus-gate-db-${BASHPID}"
    # shellcheck disable=SC2064  # expanded now, as the variable is gone by the time the trap runs
    trap "docker rm -fv '${database}' >/dev/null 2>&1 || true" EXIT
    docker run -d --rm --label "${RUN_LABEL}" --name "${database}" --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=gate "${POSTGRES_IMAGE}" >/dev/null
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
    use_go
    DOCKER_ARGS+=(--network "container:${database}" -e "TEST_PG_CONNECT=postgres://postgres:gate@127.0.0.1:5432/postgres")
    # -count=1: never a cached result, as the database is outside the cache
    run_image "${GO_IMAGE}" go test -race -count=1 ./...
}

step_network() {
    local name="lancensus-gate-network-${BASHPID}" subnet="10.213.78" cache
    local -a DOCKER_ARGS=()
    # shellcheck disable=SC2064  # expanded now, as the variable is gone by the time the trap runs
    trap "docker rm -fv '${name}' >/dev/null 2>&1 || true; docker network rm '${name}' >/dev/null 2>&1 || true" EXIT
    cache="$(cache_dir go)"
    use_go
    run_image "${GO_IMAGE}" go test -c -o /cache/lancensus-arp.test ./internal/arp
    docker network create --subnet "${subnet}.0/24" "${name}" >/dev/null
    docker run -d --label "${RUN_LABEL}" --name "${name}" --network "${name}" --ip "${subnet}.20" "${POSTGRES_IMAGE}" sleep 120 >/dev/null
    # As root, as only then does Docker's NET_RAW reach a program without a file capability
    DOCKER_ARGS=(--network "${name}" --cap-drop ALL --cap-add NET_RAW -e "TEST_NEIGHBOUR=${subnet}.20" -v "${cache}/lancensus-arp.test:/arp.test:ro")
    run_image "${GO_IMAGE}" /arp.test -test.run TestRealNetwork -test.v
}
