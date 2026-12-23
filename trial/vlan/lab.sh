#!/usr/bin/env bash
# Runs vlan-trial against a virtual network: a VLAN-aware switch with a trunk to the scanner. Needs no root, as it is
# all inside a user namespace, and it touches no real network.
#
#   scanner --trunk-- switch --+-- lan      192.168.1.20    untagged
#                              +-- plain    192.168.10.20   VLAN 10, with a default route
#                              +-- strict   192.168.10.21   VLAN 10, no default route, rp_filter=1
#                              +-- picky    192.168.10.22   VLAN 10, arp_ignore=2 (answers its own subnet only)
#                              +-- other    192.168.20.20   VLAN 20
#                              +-- router   .1 of all three, one MAC, over a trunk
# A scan that finds nothing is a result here, not a failure
# shellcheck disable=SC2310
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

if [[ "${1:-}" != "inside" ]]; then
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/vlan-trial .
    # Each group of checks has a virtual network of its own, so they can run at the same time.
    groups=(manual interface auto)
    pids=()
    for group in "${groups[@]}"; do
        unshare --user --map-root-user --net --mount ./lab.sh inside "${group}" >"dist/lab-${group}.txt" 2>&1 &
        pids+=("$!")
    done
    status=0
    for pid in "${pids[@]}"; do
        wait "${pid}" || status=1
    done
    for group in "${groups[@]}"; do
        cat "dist/lab-${group}.txt"
    done
    exit "${status}"
fi

in_ns() { nsenter --net="/run/netns/$1" "${@:2}"; }

# As the image will run it: no capability but NET_RAW.
trial() {
    in_ns scanner setpriv --bounding-set=-all,+net_raw --inh-caps=-all ./dist/vlan-trial -wait 150ms "$@"
}

title() { printf '\n===== %s =====\n' "$1"; }

add_host() { # name, last byte of the MAC, VLAN of an access port or "trunk"
    ip netns add "$1"
    ip link add dev "p-$1" type veth peer name eth0 address "02:00:00:00:00:$2" netns "$1"
    ip link set dev "p-$1" master switch up
    if [[ "$3" == "trunk" ]]; then
        bridge vlan add dev "p-$1" vid 10
        bridge vlan add dev "p-$1" vid 20
    elif [[ "$3" != "1" ]]; then
        bridge vlan del dev "p-$1" vid 1
        bridge vlan add dev "p-$1" vid "$3" pvid untagged
    fi
    in_ns "$1" ip link set dev lo up
    in_ns "$1" ip link set dev eth0 up
}

mount -t tmpfs tmpfs /run
ip link add dev switch type bridge vlan_filtering 1 mcast_snooping 0
ip link set dev switch up

add_host scanner 02 trunk
add_host lan 20 1
add_host plain a0 10
add_host strict a1 10
add_host picky a2 10
add_host other b0 20
add_host router 01 trunk

in_ns scanner ip addr add 192.168.1.2/24 dev eth0
in_ns scanner ip route add default via 192.168.1.1
in_ns lan ip addr add 192.168.1.20/24 dev eth0
in_ns plain ip addr add 192.168.10.20/24 dev eth0
in_ns plain ip route add default via 192.168.10.1
in_ns strict ip addr add 192.168.10.21/24 dev eth0
in_ns strict sysctl -qw net.ipv4.conf.all.rp_filter=1
in_ns picky ip addr add 192.168.10.22/24 dev eth0
in_ns picky ip route add default via 192.168.10.1
in_ns picky sysctl -qw net.ipv4.conf.all.arp_ignore=2
in_ns other ip addr add 192.168.20.20/24 dev eth0
in_ns other ip route add default via 192.168.20.1
in_ns router ip addr add 192.168.1.1/24 dev eth0
for vlan in 10 20; do
    in_ns router ip link add link eth0 name "eth0.${vlan}" type vlan id "${vlan}"
    in_ns router ip addr add "192.168.${vlan}.1/24" dev "eth0.${vlan}"
    in_ns router ip link set dev "eth0.${vlan}" up
done
sleep 1

if [[ "$2" == "manual" ]]; then
title "1. Untagged, as a check of the lab"
trial -subnet 192.168.1.0/24
title "2. VLAN 10"
trial -subnet 192.168.10.0/24 -vlan 10 -source 192.168.10.250
title "3. VLAN 20"
trial -subnet 192.168.20.0/24 -vlan 20
title "4. VLAN 10's subnet with VLAN 20's tag: only the router, as Linux answers for all its own addresses"
trial -subnet 192.168.10.0/24 -vlan 20
title "5. arp-scan on VLAN 10, to compare"
in_ns scanner arp-scan --quiet --plain --interface=eth0 --vlan=10 192.168.10.0/24 || true
title "6. arp-scan on VLAN 10, sender 0.0.0.0"
in_ns scanner arp-scan --quiet --plain --interface=eth0 --vlan=10 --arpspa=0.0.0.0 192.168.10.0/24 || true

title "7. VLAN 10, listening with ETH_P_ARP"
trial -subnet 192.168.10.0/24 -vlan 10 -arp-only
fi

if [[ "$2" == "interface" ]]; then
title "8. VLAN 10, when the scanner's host also has an eth0.10 interface"
in_ns scanner ip link add link eth0 name eth0.10 type vlan id 10
in_ns scanner ip link set dev eth0.10 up
trial -subnet 192.168.10.0/24 -vlan 10
title "9. The same, listening with ETH_P_ARP"
trial -subnet 192.168.10.0/24 -vlan 10 -arp-only
fi

if [[ "$2" == "auto" ]]; then
title "10. No options: main network, VLAN 20 from the host's eth0.20, VLAN 10 by listening"
in_ns scanner ip link add link eth0 name eth0.20 type vlan id 20
in_ns scanner ip addr add 192.168.20.2/24 dev eth0.20
in_ns scanner ip link set dev eth0.20 up
# Ordinary chatter on VLAN 10: looking for an address that isn't there broadcasts an ARP request.
(for _ in {1..8}; do
    in_ns plain bash -c 'echo > /dev/udp/192.168.10.99/9' || true
    sleep 1
done) 2>/dev/null &
trial -listen 5s
wait

title "11. No options, and every VLAN silent: must find only the main network"
in_ns scanner ip link del dev eth0.20
sleep 4
trial -listen 5s
fi
