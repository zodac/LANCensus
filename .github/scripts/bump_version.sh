#!/bin/sh
# Prepares the next release after publishing one: bumps VERSION to the next patch version, empties RELEASE_NOTES.md
# (now in the GitHub release), and commits both.
#
# Usage: .github/scripts/bump_version.sh <released version>
set -eu

current_version="${1}"
major_minor="${current_version%.*}"
patch="${current_version##*.}"
next_version="${major_minor}.$((patch + 1))"

echo "Bumping version to ${next_version}"
echo "${next_version}" > VERSION
: > RELEASE_NOTES.md
git add -- RELEASE_NOTES.md VERSION
git commit -m "[CI] Prepare next version: ${next_version}"
