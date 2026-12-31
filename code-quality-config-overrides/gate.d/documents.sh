# shellcheck shell=bash

add_step compose "The example Compose files are valid, with doc/.env.template" 'doc/docker-compose-example*.yml' doc/.env.template
add_step overview "The README has what the Docker Hub overview takes from it" README.md
add_step notices "Every dependency has a licence file, for the notices made at release"

step_compose() {
    local file
    for file in doc/docker-compose-example.yml doc/docker-compose-example-full.yml; do
        POSTGRES_PASSWORD=gate docker compose --file "${file}" --env-file doc/.env.template config --quiet
    done
}

step_overview() {
    .github/scripts/generate_docker_hub_overview.sh >/dev/null
}

step_notices() {
    .github/scripts/generate_notices.sh --check
}
