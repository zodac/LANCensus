#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  generate_fonts.sh
#
# Description:  Writes frontend/src/fonts/: Chivo and Chivo Mono, cut down to Latin letters and the weights the interface
#               uses, with their licence. The ready-made web versions leave out the slashed zero, so they are made here from
#               the originals. Only needed again to change what they hold or to take a newer version (FONTS_REVISION).
#
# Usage:        .github/scripts/generate_fonts.sh      (from the repository root)
#
# Requirements: curl, docker
# ------------------------------------------------------------------------------
set -euo pipefail

FONTS_REVISION="2a5343a52372916a8736f3ba378d100aa33e303c" # of https://github.com/google/fonts
FONTTOOLS_VERSION="4.69.1"
BROTLI_VERSION="1.2.1"
PYTHON_IMAGE="python:3.14-slim"
CHARACTERS="U+0000-024F,U+02B0-02FF,U+0300-036F,U+1E00-1EFF,U+2000-206F,U+20A0-20BF,U+2122,U+2190-2193,U+2212"
OUT_DIR="frontend/src/fonts"

source="https://raw.githubusercontent.com/google/fonts/${FONTS_REVISION}/ofl"
host_uid="$(id -u)"
host_gid="$(id -g)"
work_dir="$(mktemp -d)"
trap 'rm -rf "${work_dir}"' EXIT

curl -fsSL --max-time 60 "${source}/chivo/Chivo%5Bwght%5D.ttf" -o "${work_dir}/chivo.ttf"
curl -fsSL --max-time 60 "${source}/chivomono/ChivoMono%5Bwght%5D.ttf" -o "${work_dir}/chivo-mono.ttf"
curl -fsSL --max-time 60 "${source}/chivo/OFL.txt" -o "${work_dir}/LICENSE.txt"

# shellcheck disable=SC2016  # expanded by the container's shell
docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -e "CHARACTERS=${CHARACTERS}" -v "${work_dir}:/work" -w /work "${PYTHON_IMAGE}" sh -euc '
        python -m venv /tmp/venv
        /tmp/venv/bin/pip install --quiet --disable-pip-version-check "$@"
        for font in chivo chivo-mono; do
            /tmp/venv/bin/fonttools varLib.instancer --quiet "${font}.ttf" wght=400:700 --output "${font}-weights.ttf"
            /tmp/venv/bin/fonttools subset "${font}-weights.ttf" "--unicodes=${CHARACTERS}" --layout-features+=zero \
                --flavor=woff2 "--output-file=${font}.woff2"
        done' sh "fonttools==${FONTTOOLS_VERSION}" "brotli==${BROTLI_VERSION}"

mkdir -p "${OUT_DIR}"
cp "${work_dir}/chivo.woff2" "${work_dir}/chivo-mono.woff2" "${work_dir}/LICENSE.txt" "${OUT_DIR}/"
chmod 644 "${OUT_DIR}"/*
ls -l "${OUT_DIR}"
