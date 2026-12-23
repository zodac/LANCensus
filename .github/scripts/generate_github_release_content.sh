#!/usr/bin/env bash
# Writes the GitHub release's body to the step's `body` output: RELEASE_NOTES.md if it has anything in it, the Docker
# image (from 1.0.0), then the changelog (CHANGELOG_CONTENT, from generate_changelog.sh).
#
# Usage: .github/scripts/generate_github_release_content.sh <version> [previous tag]
set -euo pipefail

VERSION="${1:?VERSION argument is required}"
PREV_TAG="${2:-}"

# shellcheck disable=SC2154  # GITHUB_OUTPUT is injected by the GitHub Actions runner
{
    echo "body<<EOF"
    if [[ -s RELEASE_NOTES.md ]]; then
        cat RELEASE_NOTES.md
        echo
        echo "---"
        echo
    fi
    if [[ "${VERSION}" == 0.* ]]; then
        echo "A development version, with no Docker image: those start at 1.0.0."
    else
        echo "Docker image pushed to Docker Hub:"
        echo "[docker pull zodac/lancensus:${VERSION}](https://hub.docker.com/r/zodac/lancensus/tags)"
    fi
    echo
    echo "## Changes${PREV_TAG:+ since ${PREV_TAG}}:"
    echo
    echo "${CHANGELOG_CONTENT:-No categorised changes}"
    echo "EOF"
} >>"${GITHUB_OUTPUT}"
