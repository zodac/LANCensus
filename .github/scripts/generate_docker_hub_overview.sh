#!/usr/bin/env bash
# Writes the Docker Hub overview to the standard output: the README's introduction, with its screenshot, and its list of
# features, up to the first heading below that. The gate runs it too, so that a changed README can't break a release.
#
# Usage: .github/scripts/generate_docker_hub_overview.sh      (from the repository root)
set -euo pipefail

overview="$(awk '
    /^## / { wanted = ($0 == "## Introduction" || $0 == "## Features") }
    /^### / { wanted = 0 }
    wanted
' README.md)"

for part in '## Introduction' '<img src="https://' '## Features' '- '; do
    if ! grep -qF -- "${part}" <<<"${overview}"; then
        echo "The README's introduction and features have no '${part}', which the Docker Hub overview needs" >&2
        exit 1
    fi
done
if grep -nE '\]\(([^h]|h[^t])|(src|srcset|href)="[^h]' <<<"${overview}" >&2; then
    echo "Links in the README's introduction and features must be full addresses, as Docker Hub shows them too" >&2
    exit 1
fi
echo "${overview}"
