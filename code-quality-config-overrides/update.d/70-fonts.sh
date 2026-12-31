# shellcheck shell=bash
# SC2310: a lookup that fails is handled where it is called, by leaving that version alone
# shellcheck disable=SC2310
#
# The tools that make the fonts: Python, fonttools and brotli, in .github/scripts/generate_fonts.sh. Moved together or not at all: Python's
# slim image has no compiler, so the packages need a ready-made build for it. The fonts themselves aren't made again: that is only needed to
# change them.
set -euo pipefail
shopt -s inherit_errexit

add_update fonts "Font tools" .github/scripts/generate_fonts.sh

update_fonts() {
    local script="${1}" name python newest tags
    local -A old=() new=()
    python="$(grep -oP '^PYTHON_IMAGE="python:\K[0-9.]+(?=-slim)' "${script}")"
    tags="$(image_tags python)"
    newest="$(sed -nE 's/^(3\.[0-9]+)-slim$/\1/p' <<< "${tags}" | sort -V | tail -n 1 || true)"
    [[ -n "${newest}" ]] || return 1
    for name in fonttools brotli; do
        old["${name}"]="$(grep -oP "^${name^^}_VERSION=\"\K[^\"]+" "${script}")"
        new["${name}"]="$(curl_get "https://pypi.org/pypi/${name}/json" | jq -r '.info.version // empty' || true)"
        [[ -n "${new[${name}]}" ]] || return 1
        if [[ "${new[${name}]%%.*}" != "${old[${name}]%%.*}" ]]; then
            note "${name}: new major version ${new[${name}]} (now ${old[${name}]})"
            new["${name}"]="${old[${name}]}"
        fi
    done
    docker run --rm --quiet "python:${newest}-slim" pip download --quiet --disable-pip-version-check --no-deps --only-binary=:all: \
        --dest /tmp/packages "fonttools==${new[fonttools]}" "brotli==${new[brotli]}" >/dev/null || return 1

    sed -i "s|^PYTHON_IMAGE=.*|PYTHON_IMAGE=\"python:${newest}-slim\"|" "${script}"
    report "python" "${python}" "${newest}"
    for name in fonttools brotli; do
        sed -i "s|^${name^^}_VERSION=.*|${name^^}_VERSION=\"${new[${name}]}\"|" "${script}"
        report "${name}" "${old[${name}]}" "${new[${name}]}"
    done
}
