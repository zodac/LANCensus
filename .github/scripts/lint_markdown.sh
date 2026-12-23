#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  lint_markdown.sh
#
# Description:  Lints every tracked Markdown file with markdownlint-cli2, from its official Docker image.
#               New files not yet added to git count too (unless ignored), so a run before a commit checks them.
#
#               The rules are code-quality-config/markdown/.markdownlint.json (the code-quality-config submodule).
#
#               The image is pinned HERE, like actionlint's in lint_workflows.sh, so the monthly dependency update can
#               bump it; .github/scripts/update_dependency_versions.sh keeps MARKDOWNLINT_IMAGE current.
#
# Usage:        .github/scripts/lint_markdown.sh      (from the repository root)
#
# Requirements: docker, git, and the code-quality-config submodule checked out
# ------------------------------------------------------------------------------
set -euo pipefail

MARKDOWNLINT_IMAGE="davidanson/markdownlint-cli2:v0.25.0"
MARKDOWNLINT_CONFIG="code-quality-config/markdown/.markdownlint.json"

if [[ ! -f "${MARKDOWNLINT_CONFIG}" ]]; then
    echo "❌ ${MARKDOWNLINT_CONFIG} not found: run \`git submodule update --init\`" >&2
    exit 1
fi

files=()
file_list="$(git ls-files --cached --others --exclude-standard '*.md')"
while IFS= read -r file; do
    # RELEASE_NOTES.md is normally empty, and is a fragment of a release's text
    [[ "${file}" == "RELEASE_NOTES.md" ]] || files+=("${file}")
done <<< "${file_list}"

docker run --rm -v "${PWD}:/repo:ro" -w /repo "${MARKDOWNLINT_IMAGE}" --config "${MARKDOWNLINT_CONFIG}" "${files[@]}"
