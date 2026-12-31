#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  plan_release.sh
#
# Description:  Decides whether the current commit should be released, and how. Writes to the step's outputs:
#
#                 release      true if there is something to release: a file that reaches the image has changed since the
#                              last release, or VERSION was edited by hand (a new minor or major)
#                 stable       true from 1.0.0. Before that, a release is a GitHub pre-release with no Docker image
#                 version      the version to release, from VERSION
#                 prev_tag     the last release's tag, or empty
#
#               Fails if the version is already released.
#
# Usage:        .github/scripts/plan_release.sh [--force]      (from the repository root; --force: release regardless)
#
# Requirements: git, with the full history and tags
# ------------------------------------------------------------------------------
set -euo pipefail

IMAGE_FILES=(.dockerignore Dockerfile LICENSE assets/logo.png assets/logo.svg backend frontend)

version="$(< VERSION)"
if [[ ! "${version}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "❌ VERSION must hold a version such as 0.1.0, not '${version}'" >&2
    exit 1
fi
released="$(git tag --list "${version}")"
if [[ -n "${released}" ]]; then
    echo "❌ ${version} is already released: bump VERSION" >&2
    exit 1
fi

prev_tag="$(git describe --tags --abbrev=0 --match='[0-9]*' 2>/dev/null || true)"
release=true
if [[ "${1:-}" != "--force" && -n "${prev_tag}" ]]; then
    next_patch="${prev_tag%.*}.$((${prev_tag##*.} + 1))" # what the last release left in VERSION
    changed="$(git diff --name-only "${prev_tag}" HEAD -- "${IMAGE_FILES[@]}")"
    if [[ -z "${changed}" && "${version}" == "${next_patch}" ]]; then
        release=false
    fi
fi
stable=true
[[ "${version%%.*}" != "0" ]] || stable=false

{
    echo "release=${release}"
    echo "stable=${stable}"
    echo "version=${version}"
    echo "prev_tag=${prev_tag}"
} | tee -a "${GITHUB_OUTPUT:-/dev/null}"
