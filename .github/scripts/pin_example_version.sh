#!/bin/sh
# Pins the image of LANCensus in the example Compose files to a version that is being released. Fails if a file doesn't
# name the image exactly once, so that none is left behind unnoticed.
#
# Usage: .github/scripts/pin_example_version.sh <version>      (from the repository root)
set -eu

version="${1:?a version is required}"

for file in doc/docker-compose-example.yml doc/docker-compose-example-full.yml; do
    count="$(grep -cE '^ +image: zodac/lancensus(:[0-9.]+)?$' "${file}" || true)"
    if [ "${count}" != "1" ]; then
        echo "❌ ${file} must have one line 'image: zodac/lancensus:<version>', not ${count}" >&2
        exit 1
    fi
    sed -i -E "s#^( +image: zodac/lancensus)(:[0-9.]+)?\$#\1:${version}#" "${file}"
    echo "${file}: ${version}"
done
