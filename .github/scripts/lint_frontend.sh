#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  lint_frontend.sh
#
# Description:  Checks the frontend: its types, ESLint and stylelint with the rules of code-quality-config, and its unit
#               tests. It works on a copy, as the shared rules look for their plugins in a directory above them, and so
#               that nothing is installed in the repository.
#
# Usage:        .github/scripts/lint_frontend.sh      (from the repository root)
#
# Requirements: docker, and the code-quality-config submodule checked out
# ------------------------------------------------------------------------------
set -euo pipefail

CACHE_DIR="${GATE_CACHE_DIR:-${HOME}/.cache/lancensus-gate}"

if [[ ! -f code-quality-config/typescript/eslint.config.mjs ]]; then
    echo "❌ code-quality-config is empty: run \`git submodule update --init\`" >&2
    exit 1
fi

node_image="$(grep -oP '^FROM .*\Knode:\S+' Dockerfile)"
host_uid="$(id -u)"
host_gid="$(id -g)"
mkdir -p "${CACHE_DIR}/npm"

# shellcheck disable=SC2016  # expanded by the container's shell
docker run --rm -u "${host_uid}:${host_gid}" --tmpfs /work:mode=1777,exec -e HOME=/tmp -e npm_config_cache=/npm \
    -v "${CACHE_DIR}/npm:/npm" -v "${PWD}:/repo:ro" -w /work "${node_image}" sh -euc '
        mkdir frontend code-quality-config
        cp -R /repo/code-quality-config/css /repo/code-quality-config/typescript code-quality-config/
        cd /repo/frontend
        for file in * .[!.]*; do
            case "${file}" in node_modules | dist | ".[!.]*") ;; *) cp -R "${file}" /work/frontend/ ;; esac
        done
        cd /work/frontend
        npm ci --ignore-scripts --no-audit --no-fund
        ln -s frontend/node_modules ../node_modules
        npm run types
        npm run lint
        npm test'
