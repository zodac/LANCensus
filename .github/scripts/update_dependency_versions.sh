#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  update_dependency_versions.sh
#
# Description:  Updates every pinned version in the project:
#                 - Go, as one group kept in lockstep: Dockerfile, lint_and_tests.sh, ai-sandbox-configuration/Dockerfile
#                 - golangci-lint, likewise: lint_and_tests.sh and ai-sandbox-configuration/Dockerfile
#                 - PostgreSQL, in lint_and_tests.sh and docker-compose.yml
#                 - The linters' and scanners' versions in .github/scripts
#                 - Node.js, in the Dockerfile
#                 - Go modules, direct and indirect
#                 - npm packages, direct and indirect. The browser tests' Docker image follows @playwright/test
#                 - The list of MAC address vendors
#                 - Git submodules, to their highest X.Y.Z tag
#                 - The sandbox's Debian packages, with the ai-sandbox submodule's own updater
#                 - GitHub Actions, to their latest release
#
#               Docker images and npm packages stay within their current MAJOR version (Go modules do too, by
#               design): a new major needs its code changes, so it is reported at the end instead of applied.
#               Pre-releases are never used.
#
#               This only edits files. Run .github/scripts/lint_and_tests.sh afterwards to prove the result.
#
# Usage:        .github/scripts/update_dependency_versions.sh      (from the repository root)
#
# Environment:  GITHUB_TOKEN         (optional) raises the GitHub API's rate limit
#               UPDATE_SUMMARY_FILE  (optional) each change made is appended here, one per line
#               UPDATE_NOTES_FILE    (optional) each new major that was not applied is appended here
#
# Requirements: bash, curl, docker, git, jq, GNU grep/sed/sort
#
# Exit codes:   0 - success, including lookups that failed and were skipped with a warning
#               1 - versions that must match have drifted apart
# ------------------------------------------------------------------------------

# Best-effort by design: each updater is called as `update_x || warn`, so one failed lookup never stops the rest.
# That is exactly what SC2310 flags, so it is disabled file-wide (as in the other projects' update scripts).
# shellcheck disable=SC2310
set -euo pipefail
shopt -s inherit_errexit

DOCKERFILE="Dockerfile"
SANDBOX_DOCKERFILE="ai-sandbox-configuration/Dockerfile"
SCRIPTS_DIR=".github/scripts"
GATE_SCRIPT="${SCRIPTS_DIR}/lint_and_tests.sh"
WORKFLOWS_DIR=".github/workflows"

NEW_MAJORS=()

# ── Output helpers ────────────────────────────────────────────────────────────

warn() { echo "  ⚠️  ${*}" >&2; }

# Reports a version, and records it in the summary if it changed
report() {
    local name="${1}" old="${2}" new="${3}"
    if [[ "${old}" == "${new}" ]]; then
        echo "  ${name}: ${new} (up to date)"
        return 0
    fi
    echo "  ${name}: ${old} → ${new}"
    if [[ -n "${UPDATE_SUMMARY_FILE:-}" ]]; then
        echo "${name}: ${old} → ${new}" >> "${UPDATE_SUMMARY_FILE}"
    fi
}

# ── Lookups ───────────────────────────────────────────────────────────────────

curl_get() { curl -fsSL --retry 2 --connect-timeout 10 --max-time 60 "${@}"; }

github_curl() {
    if [[ -n "${GITHUB_TOKEN:-}" ]]; then
        curl_get -H "Authorization: Bearer ${GITHUB_TOKEN}" "${@}"
    else
        curl_get "${@}"
    fi
}

is_prerelease() {
    [[ "${1,,}" =~ (^|[^a-z0-9])(alpha|beta|rc|cr|snapshot|milestone|preview|pre|ea|nightly|canary|dev|next|unstable)[0-9]*([^a-z0-9]|$) ]]
}

# The latest stable release tag of a GitHub repository
latest_github_release() {
    local tag
    tag="$(github_curl "https://api.github.com/repos/${1}/releases/latest" | jq -r '.tag_name // empty')"
    if [[ -z "${tag}" ]] || is_prerelease "${tag}"; then
        warn "No stable release found for ${1}, skipping"
        return 1
    fi
    echo "${tag}"
}

# Every tag of a Docker Hub image, from the registry (complete, unlike the paginated Docker Hub API)
list_image_tags() {
    local repo="${1}" token
    [[ "${repo}" == */* ]] || repo="library/${repo}"
    token="$(curl_get "https://auth.docker.io/token?service=registry.docker.io&scope=repository:${repo}:pull" | jq -r .token)"
    curl_get -H "Authorization: Bearer ${token}" "https://registry-1.docker.io/v2/${repo}/tags/list?n=100000" | jq -r '.tags[]'
}

# The newest X.Y.Z of an image within the current major. The version may have a prefix (v) and a suffix (-alpine),
# which are kept: image, prefix, current version, suffix.
newest_image_version() {
    local image="${1}" prefix="${2}" current="${3}" suffix="${4}" versions major newest highest
    major="${current%%.*}"
    versions="$(list_image_tags "${image}" | sed -nE "s/^${prefix}([0-9]+\.[0-9]+\.[0-9]+)${suffix}$/\1/p" | sort -V)"
    newest="$(grep -E "^${major}\." <<< "${versions}" | tail -1)"
    highest="$(tail -1 <<< "${versions}")"
    if [[ "${highest%%.*}" != "${major}" ]]; then
        NEW_MAJORS+=("${image}: ${current} → ${highest}")
    fi
    NEWEST="${newest}"
}

# Updates one image wherever it is pinned: image, prefix, suffix, then the files (the first holds the current version)
update_image() {
    local image="${1}" prefix="${2}" suffix="${3}" current
    shift 3
    current="$(grep -oP "\b\Q${image}:${prefix}\E\K[0-9]+\.[0-9]+\.[0-9]+(?=\Q${suffix}\E)" "${1}" | head -1)"
    NEWEST=""
    newest_image_version "${image}" "${prefix}" "${current}" "${suffix}"
    [[ -n "${NEWEST}" ]] || { warn "No tag found for ${image}"; return 1; }
    sed -i -E "s#(\b${image}:${prefix})[0-9]+\.[0-9]+\.[0-9]+${suffix}#\1${NEWEST}${suffix}#g" "${@}"
    report "${image}" "${current}" "${NEWEST}"
}

# ── Docker images ─────────────────────────────────────────────────────────────

# Go's images are published per distribution, not always at the same moment: moved only once both exist
update_go() {
    local current newest tags
    current="$(grep -oP 'golang:\K[0-9.]+(?=-alpine)' "${DOCKERFILE}")"
    tags="$(list_image_tags golang)"
    newest="$(sed -nE 's/^(1\.[0-9]+\.[0-9]+)-alpine$/\1/p' <<< "${tags}" | sort -V | tail -1)"
    if [[ -z "${newest}" ]] || ! grep -qx "${newest}-trixie" <<< "${tags}"; then
        warn "golang:${newest:-?}-trixie is not published yet, skipping Go"
        return 0
    fi
    sed -i -E "s#golang:[0-9.]+-(alpine|trixie)#golang:${newest}-\1#g" "${DOCKERFILE}" "${GATE_SCRIPT}" "${SANDBOX_DOCKERFILE}"
    report "Go" "${current}" "${newest}"
}

# PostgreSQL's versions have two parts, and its new majors can't read the old data, so it stays within its major too
update_postgres() {
    local files=("${GATE_SCRIPT}" docker-compose.yml)
    local current versions newest highest
    current="$(grep -oP 'postgres:\K[0-9]+\.[0-9]+(?=-alpine)' "${GATE_SCRIPT}")"
    versions="$(list_image_tags postgres | sed -nE 's/^([0-9]+\.[0-9]+)-alpine$/\1/p' | sort -V)"
    newest="$(grep -E "^${current%%.*}\." <<< "${versions}" | tail -1)"
    highest="$(tail -1 <<< "${versions}")"
    [[ -n "${newest}" ]] || return 1
    if [[ "${highest%%.*}" != "${current%%.*}" ]]; then
        NEW_MAJORS+=("PostgreSQL: ${newest} → ${highest}")
    fi
    sed -i -E "s#\bpostgres:[0-9]+\.[0-9]+-alpine#postgres:${newest}-alpine#g" "${files[@]}"
    report "PostgreSQL" "${current}" "${newest}"
}

update_images() {
    update_go || warn "Go was not updated"
    update_image node "" -alpine "${DOCKERFILE}" || warn "Node.js was not updated"
    update_image golangci/golangci-lint v "" "${GATE_SCRIPT}" "${SANDBOX_DOCKERFILE}" || warn "golangci-lint was not updated"
    update_image anchore/grype v "" "${GATE_SCRIPT}" || warn "grype was not updated"
    update_postgres || warn "PostgreSQL was not updated"
    update_image rhysd/actionlint "" "" "${SCRIPTS_DIR}/lint_workflows.sh" || warn "actionlint was not updated"
    update_image koalaman/shellcheck v "" "${SCRIPTS_DIR}/lint_shell_scripts.sh" || warn "ShellCheck was not updated"
    update_image hadolint/hadolint v "" "${SCRIPTS_DIR}/lint_dockerfiles.sh" || warn "hadolint was not updated"
    update_image davidanson/markdownlint-cli2 v "" "${SCRIPTS_DIR}/lint_markdown.sh" || warn "markdownlint was not updated"
}

# ── Go modules ────────────────────────────────────────────────────────────────

update_go_modules() {
    local go_image host_uid host_gid before after line name old new
    go_image="$(grep -oP '^GO_IMAGE="\K[^"]+' "${GATE_SCRIPT}")"
    host_uid="$(id -u)"
    host_gid="$(id -g)"
    before="$(<backend/go.mod)"
    docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -e GOPATH=/tmp/go -v "${PWD}/backend:/src" -w /src "${go_image}" \
        sh -c 'go get -u ./... && go mod tidy' >/dev/null || return 1
    after="$(<backend/go.mod)"
    while IFS= read -r line; do
        read -r name new _ <<< "${line}"
        old="$(awk -v name="${name}" '$1 == name { print $2 }' <<< "${before}")"
        [[ -z "${old}" ]] || report "${name}" "${old}" "${new}"
    done < <(awk '$2 ~ /^v[0-9]/ && !/indirect/' <<< "${after}" || true)

    old="$(grep -oP '^GOVULNCHECK_VERSION="\K[^"]+' "${GATE_SCRIPT}")"
    new="$(curl_get https://proxy.golang.org/golang.org/x/vuln/@latest | jq -r .Version)"
    [[ "${new}" == v* ]] || return 1
    sed -i "s|^GOVULNCHECK_VERSION=.*|GOVULNCHECK_VERSION=\"${new}\"|" "${GATE_SCRIPT}"
    report "govulncheck" "${old}" "${new}"
}

# ── npm packages ──────────────────────────────────────────────────────────────

update_npm_packages() {
    local node_image host_uid host_gid before after name new old latest outdated playwright
    node_image="$(grep -oP '^FROM .*\Knode:\S+' "${DOCKERFILE}")"
    host_uid="$(id -u)"
    host_gid="$(id -g)"
    before="$(<frontend/package-lock.json)"
    # Pinned exactly, as its Docker image must be of the same version and may be published later
    playwright="$(curl_get https://registry.npmjs.org/@playwright/test/latest | jq -r .version)"
    if [[ "${playwright}" == 1.* ]] && curl_get -o /dev/null \
        -H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json' \
        "https://mcr.microsoft.com/v2/playwright/manifests/v${playwright}-noble"; then
        sed -i -E "s|(\"@playwright/test\": \")[^\"]+|\1${playwright}|" frontend/package.json
    else
        warn "Playwright ${playwright} has no Docker image yet, skipping it"
    fi
    docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -v "${PWD}/frontend:/src" -w /src "${node_image}" \
        npm update --save --package-lock-only --ignore-scripts --no-audit --no-fund >/dev/null || return 1
    after="$(<frontend/package-lock.json)"
    while read -r name new; do
        old="$(jq -r --arg name "node_modules/${name}" '.packages[$name].version // "new"' <<< "${before}")"
        report "${name}" "${old}" "${new}"
    done < <(jq -r '.packages as $all | $all[""] | (.dependencies + .devDependencies) | keys[]
        | "\(.) \($all["node_modules/" + .].version)"' <<< "${after}" || true)

    # It exits with 1 when it finds any
    outdated="$(docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -v "${PWD}/frontend:/src:ro" -w /src "${node_image}" \
        npm outdated --json || true)"
    while read -r name new latest; do
        NEW_MAJORS+=("${name}: ${new} → ${latest}")
    done < <(jq -r 'to_entries[] | select(.value.wanted != .value.latest) | "\(.key) \(.value.wanted) \(.value.latest)"' <<< "${outdated}" || true)
}

# ── Submodules ────────────────────────────────────────────────────────────────

update_submodules() {
    local path current newest
    while IFS= read -r path; do
        # ai-sandbox is mounted read-only inside the sandbox itself: only the host (or the CI) can move it
        if [[ ! -w "${path}" ]]; then
            warn "${path} is read-only here, skipping"
            continue
        fi
        git -C "${path}" fetch --tags --quiet || { warn "Could not fetch ${path}, skipping"; continue; }
        current="$(git -C "${path}" describe --tags --always)"
        newest="$(git -C "${path}" tag | grep -E '^[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)"
        if [[ -z "${newest}" ]] || ! git -C "${path}" checkout --quiet "${newest}"; then
            warn "${path} could not be moved to '${newest}', skipping"
            continue
        fi
        report "${path}" "${current}" "${newest}"
    done < <(git config -f .gitmodules --get-regexp '\.path$' | awk '{ print $2 }' || true)
}

# ── GitHub Actions ────────────────────────────────────────────────────────────

update_github_actions() {
    local ref action current newest
    while IFS= read -r ref; do
        action="${ref%@*}"
        current="${ref#*@}"
        newest="$(latest_github_release "${action}")" || continue
        sed -i "s|${action}@${current}\b|${action}@${newest}|g" "${WORKFLOWS_DIR}"/*.yml
        report "${action}" "${current}" "${newest}"
    done < <(grep -rhoP 'uses:\s+\K[\w.-]+/[\w.-]+@\S+' "${WORKFLOWS_DIR}" | sort -u || true)
}

# ── Consistency ───────────────────────────────────────────────────────────────

# Versions pinned in several files must still agree: a mismatch would test one toolchain and release another
verify_pins_match() {
    local pattern versions count failed=0
    for pattern in 'golang:\K[0-9.]+' 'golangci-lint:v\K[0-9.]+'; do
        versions="$(grep -hoP "${pattern}" "${DOCKERFILE}" "${GATE_SCRIPT}" "${SANDBOX_DOCKERFILE}" | sort -u)"
        count="$(wc -l <<< "${versions}")"
        if [[ "${count}" -ne 1 ]]; then
            echo "❌ Versions have drifted apart for '${pattern}':" "${versions//$'\n'/, }" >&2
            failed=1
        fi
    done
    return "${failed}"
}

# ── Entry point ───────────────────────────────────────────────────────────────

echo "🔍 Docker images"
update_images
echo "🔍 Go modules"
update_go_modules || warn "The Go modules were not updated"
echo "🔍 npm packages"
update_npm_packages || warn "The npm packages were not updated"
echo "🔍 Vendor list"
"${SCRIPTS_DIR}/update_vendor_list.sh" || warn "The vendor list was not updated"
echo "🔍 Submodules"
update_submodules || warn "The submodules were not updated"
echo "🔍 Sandbox Debian packages"
ai-sandbox/sandbox.sh update-versions --project-only --packages-only || warn "The sandbox's packages were not updated"
echo "🔍 GitHub Actions"
update_github_actions || warn "The GitHub Actions were not updated"

verify_pins_match

if [[ "${#NEW_MAJORS[@]}" -gt 0 ]]; then
    echo "ℹ️  New major versions, to apply by hand:"
    printf '  - %s\n' "${NEW_MAJORS[@]}"
    if [[ -n "${UPDATE_NOTES_FILE:-}" ]]; then
        printf '%s\n' "${NEW_MAJORS[@]}" >> "${UPDATE_NOTES_FILE}"
    fi
fi
echo "✅ Dependency version update complete"
