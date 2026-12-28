#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  benchmark.sh
#
# Description:  Measures the app with a large home (frontend/benchmark/): how long requests and the home page take, and how
#               much memory and processor time the app and its database use. It takes the limits and PostgreSQL's settings from
#               doc/docker-compose-example-full.yml, so it measures what people run. With several versions it compares them.
#
#               It isn't part of the gate, as the numbers depend on the machine: compare only those of one run, and leave the
#               machine alone meanwhile. A version takes about a minute, after its build.
#
# Usage:        .github/scripts/benchmark.sh [version...]      (from the repository root)
#
#               A version is a commit, branch or tag, or `.` for the files as they are now, which is the default. To see what
#               uncommitted changes do: .github/scripts/benchmark.sh HEAD .
#
# Requirements: curl, docker with compose, git, jq
# ------------------------------------------------------------------------------
set -euo pipefail
shopt -s inherit_errexit

CACHE_DIR="${GATE_CACHE_DIR:-${HOME}/.cache/lancensus-gate}"
SCANS=3 # as many as the test "scans" makes

versions=("${@}")
[[ "${#versions[@]}" -gt 0 ]] || versions=(.)
node_image="$(grep -oP '^FROM .*\Knode:\S+' Dockerfile)"
playwright_version="$(jq -r '.devDependencies["@playwright/test"]' frontend/package.json)"
playwright_image="mcr.microsoft.com/playwright:v${playwright_version}-noble"
name="lancensus-benchmark" # always the same, so that the next run removes what a killed one left
subnet="10.213.81"
address="http://${subnet}.10:8282"
work_dir="$(mktemp -d)"
host_uid="$(id -u)"
host_gid="$(id -g)"

remove_containers() {
    docker rm -fv "${name}" "${name}-db" "${name}-browser" >/dev/null 2>&1 || true
}

# shellcheck disable=SC2329  # called by the trap
clean_up() {
    remove_containers
    docker network rm "${name}" >/dev/null 2>&1 || true
    docker image rm "${name}" >/dev/null 2>&1 || true
    rm -rf "${work_dir}"
}
trap clean_up EXIT

fail() {
    echo "❌ ${*}" >&2
    exit 1
}

for version in "${versions[@]}"; do
    [[ "${version}" == "." ]] || git rev-parse --verify --quiet "${version}^{commit}" >/dev/null || fail "There is no version '${version}'"
done

compose="$(POSTGRES_PASSWORD=benchmark docker compose --file doc/docker-compose-example-full.yml config --format json)"
from_compose() { jq -r "${1}" <<< "${compose}"; }

# The options of docker run for the limits of a service
limits_of() {
    from_compose ".services[\"${1}\"] | .deploy.resources.limits as \$l
        | \"--cpus\", \$l.cpus, \"--memory\", \$l.memory, \"--memory-swap\", .memswap_limit, \"--pids-limit\", \$l.pids"
}
limits="$(limits_of lancensus)"
mapfile -t app_limits <<< "${limits}"
limits="$(limits_of lancensus-db)"
mapfile -t database_limits <<< "${limits}"
arguments="$(from_compose '.services["lancensus-db"].command[]')"
mapfile -t database_command <<< "${arguments}"
database_image="$(from_compose '.services["lancensus-db"].image')"
go_memory="$(from_compose '.services.lancensus.environment.GOMEMLIMIT')"

mkdir -p "${CACHE_DIR}/npm" "${work_dir}/tests" "${work_dir}/results"
cp -R frontend/package.json frontend/package-lock.json frontend/tsconfig.json frontend/playwright.benchmark.config.ts \
    frontend/benchmark "${work_dir}/tests/"
docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -e npm_config_cache=/npm -v "${CACHE_DIR}/npm:/npm" \
    -v "${work_dir}/tests:/work" -w /work "${node_image}" npm ci --ignore-scripts --no-audit --no-fund >/dev/null

query() { docker exec -i "${name}-db" psql -U lancensus -d lancensus --quiet -v ON_ERROR_STOP=1 "${@}"; }

wait_for_scan() {
    local last_scan
    for _ in {1..60}; do
        last_scan="$(curl -fsS --max-time 5 "${address}/api/status" 2>/dev/null | jq -r '.lastScan' || true)"
        [[ "${last_scan:-null}" == "null" ]] || return 0
        sleep 0.5
    done
    docker logs --tail 20 "${name}" >&2
    fail "The app didn't scan"
}

measure() { # which test, results
    if ! docker run --rm --init --ipc host --name "${name}-browser" --network "${name}" -u "${host_uid}:${host_gid}" -e HOME=/tmp \
        -e "APP_ADDRESS=${address}" -e "RESULTS=/results/$(basename "${2}")" -v "${work_dir}/results:/results" -v "${work_dir}/tests:/work:ro" \
        -w /work "${playwright_image}" npx playwright test --config playwright.benchmark.config.ts --grep "${1}" > "${work_dir}/log" 2>&1; then
        cat "${work_dir}/log" >&2
        docker inspect --format 'The app is {{.State.Status}}, out of memory: {{.State.OOMKilled}}' "${name}" >&2
        fail "'${1}' failed"
    fi
}

ticks="$(getconf CLK_TCK)" # in a second
# In milliseconds
app_cpu() { awk -v "ticks=${ticks}" '{ print int(($14 + $15) * 1000 / ticks) }' "/proc/${app_pid}/stat"; }
database_cpu() { docker exec "${name}-db" cat /sys/fs/cgroup/cpu.stat | awk '$1 == "usage_usec" { print int($2 / 1000) }'; }
app_memory() { awk -v "field=${1}:" '$1 == field { print int($2 / 1024) " MB" }' "/proc/${app_pid}/status"; }
# Without the files that it caches, which PostgreSQL's limit makes room for
database_memory() { docker exec "${name}-db" cat /sys/fs/cgroup/memory.stat | awk '$1 == "anon" || $1 == "shmem" { sum += $2 } END { print int(sum / 1048576) " MB" }'; }

benchmark() { # results
    local results="${1}" cpu cpu_after database database_after memory app_pid
    record() { printf '%s\t%s\n' "${@}" >> "${results}"; }
    remove_containers
    docker run -d --name "${name}-db" --network "${name}" "${database_limits[@]}" -e POSTGRES_USER=lancensus -e POSTGRES_DB=lancensus \
        -e POSTGRES_PASSWORD=benchmark "${database_image}" "${database_command[@]}" -cshared_preload_libraries=pg_stat_statements >/dev/null
    docker run -d --name "${name}" --network "${name}" --ip "${subnet}.10" --read-only --cap-drop ALL --cap-add NET_RAW "${app_limits[@]}" \
        -e "GOMEMLIMIT=${go_memory}" -e SCAN_INTERVAL=24h -e "DB_HOST=${name}-db" -e DB_PASSWORD=benchmark "${name}" >/dev/null
    wait_for_scan
    docker stop "${name}" >/dev/null
    query < frontend/benchmark/history.sql >/dev/null
    docker start "${name}" >/dev/null
    wait_for_scan
    app_pid="$(docker inspect --format '{{.State.Pid}}' "${name}")"
    memory="$(app_memory VmRSS)"
    record "App, memory at first" "${memory}"

    cpu="$(app_cpu)"
    database="$(database_cpu)"
    measure scans "${results}"
    cpu_after="$(app_cpu)"
    database_after="$(database_cpu)"
    record "App, processor for a scan" "$(((cpu_after - cpu) / SCANS)) ms"
    record "Database, processor for a scan" "$(((database_after - database) / SCANS)) ms"

    query -c "SELECT pg_stat_statements_reset()" >/dev/null
    measure use "${results}"
    memory="$(app_memory VmHWM)"
    record "App, most memory in use" "${memory}"
    memory="$(database_memory)"
    record "Database, memory in use" "${memory}"
    query -c "SELECT calls, round(mean_exec_time::numeric, 2) AS ms, (shared_blks_hit + shared_blks_read) / calls AS blocks,
        left(regexp_replace(query, '\s+', ' ', 'g'), 90) AS query FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 5" > "${results}.queries"

    measure import "${results}"
    memory="$(app_memory VmHWM)"
    record "App, most memory in the import" "${memory}"
}

docker network rm "${name}" >/dev/null 2>&1 || remove_containers
docker network rm "${name}" >/dev/null 2>&1 || true
docker network create --subnet "${subnet}.0/24" "${name}" >/dev/null
files=()
for i in "${!versions[@]}"; do
    version="${versions[${i}]}"
    echo "Measuring ${version}…" >&2
    if [[ "${version}" == "." ]]; then
        docker build --quiet -t "${name}" . >/dev/null
    else
        git archive "${version}" | docker build --quiet -t "${name}" - >/dev/null
    fi
    files+=("${work_dir}/results/${i}")
    benchmark "${files[${i}]}"
done

for i in "${!versions[@]}"; do
    echo
    echo "The queries that take the most time in ${versions[${i}]}:"
    cat "${files[${i}]}.queries"
done
# A line for each result, with a column for each version
printf '%-34s' ""
printf '%14.13s' "${versions[@]}"
echo
awk -F '\t' '!($1 in line) { names[++count] = $1 } { line[$1] = line[$1] sprintf("%14s", $2) }
    END { for (i = 1; i <= count; i++) printf "%-34s%s\n", names[i], line[names[i]] }' "${files[@]}"
