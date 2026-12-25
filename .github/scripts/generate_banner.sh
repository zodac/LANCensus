#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  generate_banner.sh
#
# Description:  Writes assets/banner.svg, the README's header: the logo and the name, in the interface's font (Chivo, bold).
#               The letters are drawn as shapes, as an image in a README can't load a font. It has its own background, the
#               logo's, so one file suits a light and a dark page. Only needed again after a change of the logo or the font.
#
# Usage:        .github/scripts/generate_banner.sh      (from the repository root)
#
# Requirements: docker
# ------------------------------------------------------------------------------
set -euo pipefail

FONTS_SCRIPT=".github/scripts/generate_fonts.sh"

python_image="$(grep -oP '^PYTHON_IMAGE="\K[^"]+' "${FONTS_SCRIPT}")"
fonttools_version="$(grep -oP '^FONTTOOLS_VERSION="\K[^"]+' "${FONTS_SCRIPT}")"
brotli_version="$(grep -oP '^BROTLI_VERSION="\K[^"]+' "${FONTS_SCRIPT}")"

banner="$(docker run --rm -i -v "${PWD}/assets/logo.svg:/logo.svg:ro" -v "${PWD}/frontend/src/fonts/chivo.woff2:/chivo.woff2:ro" \
    "${python_image}" sh -euc '
        pip install --quiet --disable-pip-version-check --root-user-action=ignore "$@" >&2
        python -' sh "fonttools==${fonttools_version}" "brotli==${brotli_version}" <<'PYTHON'
import re

from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

NAME = "LANCensus"
HEIGHT, LOGO, FONT_SIZE = 96, 76, 52
MARGIN = (HEIGHT - LOGO) / 2
TEXT_LEFT, TEXT_RIGHT = MARGIN + LOGO + 8, 26

with open("/logo.svg", encoding="utf-8") as file:
    logo = file.read()
drawing = re.search(r"</title>\s*(<rect [^>]*fill=\"(#\w+)\"/>)(.*)</svg>", logo, re.DOTALL)
size = float(re.search(r'viewBox="0 0 (\d+) \1"', logo)[1])
background, shapes = drawing[2], re.sub(r">\s+<", "><", drawing[3]).strip()
colour = re.search(r'stroke="(#\w+)"', shapes)[1]

font = instantiateVariableFont(TTFont("/chivo.woff2"), {"wght": 700})
glyphs, names, scale = font.getGlyphSet(), font.getBestCmap(), FONT_SIZE / font["head"].unitsPerEm
baseline = (HEIGHT + font["OS/2"].sCapHeight * scale) / 2
pen, x = SVGPathPen(glyphs, ntos=lambda number: f"{number:.2f}".rstrip("0").rstrip(".")), TEXT_LEFT
for letter in NAME:
    glyph = glyphs[names[ord(letter)]]
    glyph.draw(TransformPen(pen, (scale, 0, 0, -scale, x, baseline)))
    x += glyph.width * scale
width = round(x + TEXT_RIGHT)

print(f"""<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{HEIGHT}" viewBox="0 0 {width} {HEIGHT}">
  <title>{NAME}</title>
  <rect width="{width}" height="{HEIGHT}" rx="20" fill="{background}"/>
  <g transform="translate({MARGIN:g} {MARGIN:g}) scale({LOGO / size:g})">{shapes}</g>
  <path fill="{colour}" d="{pen.getCommands()}"/>
</svg>""")
PYTHON
)"

echo "${banner}" > assets/banner.svg
ls -l assets/banner.svg
