package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Netlink attribute numbers, from linux/if_link.h.
const (
	iflaLink     = 5
	iflaLinkInfo = 18
	infoKind     = 1
	infoData     = 2
	vlanID       = 1

	packetOutgoing = 4
)

type target struct {
	vlan   int
	subnet netip.Prefix
}

// auto finds everything a scan needs: the interface and subnet from the host, VLANs from the host and by listening.
func auto(name string, listenFor, wait time.Duration) error {
	if name == "" {
		var err error
		if name, err = defaultInterface(); err != nil {
			return err
		}
	}
	ifi, err := net.InterfaceByName(name)
	if err != nil {
		return fmt.Errorf("interface %q: %w", name, err)
	}
	own, ok := interfacePrefix(ifi)
	if !ok {
		return fmt.Errorf("interface %q has no IPv4 address", name)
	}
	fmt.Printf("Interface %s, address %s\n", name, own)
	if _, statErr := os.Stat("/sys/class/net/" + name + "/wireless"); statErr == nil {
		fmt.Println("NOTE: this is Wi-Fi, which normally carries no VLAN tags. Use a wired machine to look for VLANs.")
	}

	fmt.Println("\n### Main network")
	if err = scanTarget(ifi, target{0, own.Masked()}, []netip.Addr{own.Addr()}, []bool{false}, wait); err != nil {
		return err
	}

	fmt.Println("\n### VLANs this host has an interface for")
	targets, err := hostVLANs(ifi)
	if err != nil {
		return err
	}
	for _, t := range targets {
		fmt.Printf("VLAN %d, subnet %s\n", t.vlan, t.subnet)
	}
	if len(targets) == 0 {
		fmt.Println("none")
	}

	fmt.Printf("\n### VLANs heard in %s of listening\n", listenFor)
	heard, frames, err := listen(ifi, listenFor)
	if err != nil {
		return err
	}
	for _, vlan := range slices.Sorted(maps.Keys(heard)) {
		if len(heard[vlan]) == 0 && slices.ContainsFunc(targets, func(t target) bool { return t.vlan == vlan }) {
			fmt.Printf("VLAN %d, already listed\n", vlan)
		} else if len(heard[vlan]) == 0 {
			fmt.Printf("VLAN %d, subnet unknown: no ARP heard on it\n", vlan)
		}
		for _, subnet := range slices.SortedFunc(maps.Keys(heard[vlan]), netip.Prefix.Compare) {
			known := slices.ContainsFunc(targets, func(t target) bool { return t.vlan == vlan && t.subnet.Overlaps(subnet) })
			if known {
				fmt.Printf("VLAN %d, already listed\n", vlan)
				continue
			}
			fmt.Printf("VLAN %d, probably %s\n", vlan, subnet)
			targets = append(targets, target{vlan, subnet})
		}
	}
	if len(heard) == 0 {
		fmt.Printf("none (%d untagged frames heard)\n", frames)
	}

	for _, t := range targets {
		fmt.Printf("\n### Scanning %s@%d:%s\n", name, t.vlan, t.subnet)
		sources := []netip.Addr{own.Addr(), netip.IPv4Unspecified()}
		if err = scanTarget(ifi, t, sources, []bool{false, true}, wait); err != nil {
			return err
		}
	}
	return nil
}

func scanTarget(ifi *net.Interface, t target, sources []netip.Addr, promisc []bool, wait time.Duration) error {
	if t.subnet.Bits() < minimumBits {
		fmt.Printf("%s is larger than /%d: not scanned\n", t.subnet, minimumBits)
		return nil
	}
	for _, src := range sources {
		for _, p := range promisc {
			found, err := scan(ifi, t.subnet, t.vlan, attempt{src, p, syscall.ETH_P_ALL}, wait)
			if err != nil {
				return err
			}
			report(found, t.vlan, src, p)
		}
	}
	return nil
}

// defaultInterface returns the interface of the default route with the lowest metric.
func defaultInterface() (string, error) {
	routes, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return "", fmt.Errorf("routes: %w", err)
	}
	best, bestMetric := "", 0
	for line := range strings.Lines(string(routes)) {
		f := strings.Fields(line) // Iface Destination Gateway Flags RefCnt Use Metric Mask ...
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		metric, convErr := strconv.Atoi(f[6])
		if convErr == nil && (best == "" || metric < bestMetric) {
			best, bestMetric = f[0], metric
		}
	}
	if best == "" {
		return "", errors.New("no default route: name the interface with -iface")
	}
	return best, nil
}

// attributes splits netlink attributes into a map by type.
func attributes(b []byte) map[uint16][]byte {
	found := map[uint16][]byte{}
	for len(b) >= 4 {
		size := int(binary.NativeEndian.Uint16(b))
		if size < 4 || size > len(b) {
			break
		}
		found[binary.NativeEndian.Uint16(b[2:])&0x3fff] = b[4:size]
		b = b[min((size+3)&^3, len(b)):]
	}
	return found
}

// hostVLANs asks the kernel for the VLAN interfaces on top of parent. Needs no privilege, unlike /proc/net/vlan.
func hostVLANs(parent *net.Interface) ([]target, error) {
	data, err := syscall.NetlinkRIB(syscall.RTM_GETLINK, syscall.AF_UNSPEC)
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	messages, err := syscall.ParseNetlinkMessage(data)
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	targets := []target{}
	for _, m := range messages {
		if m.Header.Type != syscall.RTM_NEWLINK || len(m.Data) < syscall.SizeofIfInfomsg {
			continue
		}
		link := attributes(m.Data[syscall.SizeofIfInfomsg:])
		info := attributes(link[iflaLinkInfo])
		id := attributes(info[infoData])[vlanID]
		if strings.TrimRight(string(info[infoKind]), "\x00") != "vlan" || len(id) < 2 || len(link[iflaLink]) < 4 ||
			int(binary.NativeEndian.Uint32(link[iflaLink])) != parent.Index {
			continue
		}
		child, childErr := net.InterfaceByIndex(int(binary.NativeEndian.Uint32(m.Data[4:])))
		if childErr != nil {
			continue
		}
		if p, ok := interfacePrefix(child); ok {
			targets = append(targets, target{int(binary.NativeEndian.Uint16(id)), p.Masked()})
		}
	}
	return targets, nil
}

// listen notes each VLAN that a frame arrives on, and guesses a /24 around each address that sends ARP on it. It sends
// nothing. Promiscuous, as a network card may otherwise drop the tags of VLANs the host doesn't use.
func listen(ifi *net.Interface, listenFor time.Duration) (map[int]map[netip.Prefix]bool, int, error) {
	fd, err := open(ifi, attempt{promisc: true, protocol: syscall.ETH_P_ALL})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = syscall.Close(fd) }()

	heard, untagged := map[int]map[netip.Prefix]bool{}, 0
	buf, oob := make([]byte, 2048), make([]byte, 128)
	for deadline := time.Now().Add(listenFor); time.Now().Before(deadline); {
		n, oobn, _, from, recvErr := syscall.Recvmsg(fd, buf, oob, 0)
		if errors.Is(recvErr, syscall.EAGAIN) || errors.Is(recvErr, syscall.EINTR) {
			continue
		}
		if recvErr != nil {
			return nil, 0, fmt.Errorf("listen: %w", recvErr)
		}
		if link, ok := from.(*syscall.SockaddrLinklayer); ok && link.Pkttype == packetOutgoing {
			continue
		}
		vlan, kind, body, ok := decode(buf[:n], oob[:oobn])
		if !ok {
			continue
		}
		if vlan == 0 {
			untagged++
			continue
		}
		if heard[vlan] == nil {
			heard[vlan] = map[netip.Prefix]bool{}
		}
		if kind != etherARP || len(body) < arpLen {
			continue
		}
		sender, _ := netip.AddrFromSlice(body[14:18])
		if sender.IsGlobalUnicast() {
			heard[vlan][netip.PrefixFrom(sender, 24).Masked()] = true
		}
	}
	return heard, untagged, nil
}
