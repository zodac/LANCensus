# shellcheck shell=bash

add_update vendors "The list of MAC address vendors"

update_vendors() {
    .github/scripts/update_vendor_list.sh
}
