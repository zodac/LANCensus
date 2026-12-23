#!/bin/bash
# ------------------------------------------------------------------------------
# Script Name:  update_vendor_list.sh
#
# Description:  Downloads the IEEE's lists of MAC address prefixes, and writes them to the compact file that the program
#               embeds. The IEEE claims no copyright in them and allows any use. Run monthly by
#               update_dependency_versions.sh.
#
# Usage:        .github/scripts/update_vendor_list.sh      (from the repository root)
#
# Requirements: curl, docker
# ------------------------------------------------------------------------------
set -euo pipefail

go_image="$(grep -oP '^GO_IMAGE="\K[^"]+' .github/scripts/lint_and_tests.sh)"
host_uid="$(id -u)"
host_gid="$(id -g)"

work_dir="$(mktemp -d)"
trap 'rm -rf "${work_dir}"' EXIT

for list in oui/oui oui28/mam oui36/oui36; do
    curl -fsSL --retry 3 --connect-timeout 10 --max-time 180 -o "${work_dir}/${list##*/}.csv" "https://standards-oui.ieee.org/${list}.csv" &
done
wait
docker run --rm -u "${host_uid}:${host_gid}" -e HOME=/tmp -v "${work_dir}:/lists" -v "${PWD}/backend:/src" -w /src "${go_image}" \
    go run ./internal/vendors/generate internal/vendors/vendors.txt.gz /lists/oui.csv /lists/mam.csv /lists/oui36.csv
