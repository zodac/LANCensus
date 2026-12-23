// Command vlan-trial is step 1 of the build order in docs/SPEC.md, and is thrown away afterwards.
//
// It sends ARP requests, with an 802.1Q tag if asked, over a raw AF_PACKET socket, and reads the replies. It tries
// each combination of sender address and promiscuous mode, because those are what can make a VLAN scan find nothing.
//
// Without -subnet it looks everything up by itself: see detect.go.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

// From linux/if_packet.h and linux/if_ether.h. The syscall package has no names for them.
const (
	packetAuxdata   = 8
	packetMRPromisc = 1
	statusVLANValid = 0x10
	auxdataLen      = 20

	etherARP  = 0x0806
	etherVLAN = 0x8100
	arpLen    = 28

	minimumBits = 20
)

var broadcast = net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}

type reply struct {
	ip   netip.Addr
	mac  string
	vlan int // 0 is untagged
}

type attempt struct {
	source   netip.Addr
	promisc  bool
	protocol int
}

func main() {
	iface := flag.String("iface", "", "interface to send on; the default route's if empty")
	subnet := flag.String("subnet", "", "IPv4 subnet to scan, such as 192.168.10.0/24; looked up if empty")
	vlan := flag.Int("vlan", 0, "VLAN to tag requests with, 1 to 4094; 0 sends them untagged")
	source := flag.String("source", "", "also try this sender address, such as an unused one inside the VLAN")
	arpOnly := flag.Bool("arp-only", false, "listen with ETH_P_ARP and not ETH_P_ALL, to show the difference")
	wait := flag.Duration("wait", 1500*time.Millisecond, "how long to listen after the last request of a round")
	listenFor := flag.Duration("listen", time.Minute, "how long to listen for VLANs, when looking everything up")
	flag.Parse()

	var err error
	switch {
	case *subnet != "":
		err = run(*iface, *subnet, *vlan, *source, *arpOnly, *wait)
	case *vlan != 0 || *source != "" || *arpOnly:
		err = errors.New("-vlan, -source and -arp-only need -subnet")
	default:
		err = auto(*iface, *listenFor, *wait)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "vlan-trial:", err)
		os.Exit(1)
	}
}

func run(name, subnet string, vlan int, source string, arpOnly bool, wait time.Duration) error {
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
	if len(ifi.HardwareAddr) != 6 {
		return fmt.Errorf("interface %q has no Ethernet address", name)
	}
	prefix, err := netip.ParsePrefix(subnet)
	if err != nil {
		return fmt.Errorf("subnet: %w", err)
	}
	if !prefix.Addr().Is4() || prefix.Bits() < minimumBits {
		return errors.New("subnet must be IPv4, and /20 or smaller")
	}
	if vlan < 0 || vlan > 4094 {
		return errors.New("vlan must be between 0 and 4094")
	}

	sources := []netip.Addr{}
	if own, ok := interfacePrefix(ifi); ok {
		sources = append(sources, own.Addr())
	}
	sources = append(sources, netip.IPv4Unspecified())
	if source != "" {
		extra, parseErr := netip.ParseAddr(source)
		if parseErr != nil || !extra.Is4() {
			return fmt.Errorf("source %q is not an IPv4 address", source)
		}
		sources = append(sources, extra)
	}

	protocol := syscall.ETH_P_ALL
	if arpOnly {
		protocol = etherARP
	}

	fmt.Printf("%s (%s), subnet %s, VLAN %d\n", name, ifi.HardwareAddr, prefix.Masked(), vlan)
	for _, src := range sources {
		for _, promisc := range []bool{false, true} {
			found, scanErr := scan(ifi, prefix.Masked(), vlan, attempt{src, promisc, protocol}, wait)
			if scanErr != nil {
				return scanErr
			}
			report(found, vlan, src, promisc)
		}
	}
	return nil
}

func report(found []reply, vlan int, src netip.Addr, promisc bool) {
	matching := 0
	for _, r := range found {
		if r.vlan == vlan {
			matching++
		}
	}
	fmt.Printf("\nsender %-15s promiscuous %-5t: %d found\n", src, promisc, matching)
	for _, r := range found {
		note := ""
		if r.vlan != vlan {
			note = "  <- WRONG VLAN, not counted"
		}
		fmt.Printf("  %-15s %s  vlan %d%s\n", r.ip, r.mac, r.vlan, note)
	}
}

func interfacePrefix(ifi *net.Interface) (netip.Prefix, bool) {
	addrs, err := ifi.Addrs()
	if err != nil {
		return netip.Prefix{}, false
	}
	for _, a := range addrs {
		if p, parseErr := netip.ParsePrefix(a.String()); parseErr == nil && p.Addr().Is4() {
			return p, true
		}
	}
	return netip.Prefix{}, false
}

func htons(v int) uint16 { return uint16(v)<<8 | uint16(v)>>8 }

// open returns a raw socket that receives every frame of one interface, with its VLAN tag as auxiliary data.
func open(ifi *net.Interface, try attempt) (int, error) {
	// Protocol 0 receives nothing until bind, so no frame from another interface gets in first.
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return 0, fmt.Errorf("raw socket (needs CAP_NET_RAW): %w", err)
	}
	if err = configure(fd, ifi, try); err != nil {
		_ = syscall.Close(fd)
		return 0, err
	}
	return fd, nil
}

func configure(fd int, ifi *net.Interface, try attempt) error {
	// The kernel takes the tag out of a received frame, and gives it back only as auxiliary data.
	if err := syscall.SetsockoptInt(fd, syscall.SOL_PACKET, packetAuxdata, 1); err != nil {
		return fmt.Errorf("PACKET_AUXDATA: %w", err)
	}
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{Usec: 20_000}); err != nil {
		return fmt.Errorf("SO_RCVTIMEO: %w", err)
	}
	if try.promisc {
		// struct packet_mreq. The kernel undoes it when the socket closes.
		mreq := make([]byte, 16)
		binary.NativeEndian.PutUint32(mreq[0:], uint32(ifi.Index))
		binary.NativeEndian.PutUint16(mreq[4:], packetMRPromisc)
		if err := syscall.SetsockoptString(fd, syscall.SOL_PACKET, syscall.PACKET_ADD_MEMBERSHIP, string(mreq)); err != nil {
			return fmt.Errorf("promiscuous mode: %w", err)
		}
	}
	if err := syscall.Bind(fd, &syscall.SockaddrLinklayer{Protocol: htons(try.protocol), Ifindex: ifi.Index}); err != nil {
		return fmt.Errorf("bind: %w", err)
	}
	return nil
}

func scan(ifi *net.Interface, prefix netip.Prefix, vlan int, try attempt, wait time.Duration) ([]reply, error) {
	fd, err := open(ifi, try)
	if err != nil {
		return nil, err
	}
	defer func() { _ = syscall.Close(fd) }()
	addr := &syscall.SockaddrLinklayer{Protocol: htons(try.protocol), Ifindex: ifi.Index}

	found := map[reply]bool{}
	for range 2 { // two rounds, as a sleeping phone often misses the first
		for ip := prefix.Addr(); prefix.Contains(ip); ip = ip.Next() {
			if err = syscall.Sendto(fd, request(ifi.HardwareAddr, try.source, ip, vlan), 0, addr); err != nil {
				return nil, fmt.Errorf("send to %s: %w", ip, err)
			}
			if err = receive(fd, ifi.HardwareAddr, prefix, found, time.Now().Add(time.Millisecond)); err != nil {
				return nil, err
			}
		}
		if err = receive(fd, ifi.HardwareAddr, prefix, found, time.Now().Add(wait)); err != nil {
			return nil, err
		}
	}

	replies := make([]reply, 0, len(found))
	for r := range found {
		replies = append(replies, r)
	}
	slices.SortFunc(replies, func(a, b reply) int {
		if c := a.ip.Compare(b.ip); c != 0 {
			return c
		}
		return strings.Compare(a.mac, b.mac)
	})
	return replies, nil
}

// request builds a broadcast "who has target?", padded to Ethernet's minimum length.
func request(mac net.HardwareAddr, source, target netip.Addr, vlan int) []byte {
	frame := slices.Concat([]byte(broadcast), []byte(mac))
	minimum := 60
	if vlan != 0 {
		frame = binary.BigEndian.AppendUint16(frame, etherVLAN)
		frame = binary.BigEndian.AppendUint16(frame, uint16(vlan))
		minimum = 64
	}
	frame = binary.BigEndian.AppendUint16(frame, etherARP)
	frame = append(frame, 0, 1, 8, 0, 6, 4, 0, 1) // Ethernet, IPv4, address lengths, request
	frame = append(frame, mac...)
	frame = append(frame, source.AsSlice()...)
	frame = append(frame, make([]byte, 6)...)
	frame = append(frame, target.AsSlice()...)
	return append(frame, make([]byte, minimum-len(frame))...)
}

// receive collects replies until the deadline, and always reads what is already waiting.
func receive(fd int, mac net.HardwareAddr, prefix netip.Prefix, found map[reply]bool, deadline time.Time) error {
	buf, oob := make([]byte, 2048), make([]byte, 128)
	for {
		flags := 0
		if time.Until(deadline) < 20*time.Millisecond {
			flags = syscall.MSG_DONTWAIT
		}
		n, oobn, _, _, err := syscall.Recvmsg(fd, buf, oob, flags)
		switch {
		case err == nil:
			if r, ok := parse(buf[:n], oob[:oobn], mac); ok && prefix.Contains(r.ip) {
				found[r] = true
			}
		case errors.Is(err, syscall.EAGAIN), errors.Is(err, syscall.EINTR):
			if !time.Now().Before(deadline) {
				return nil
			}
			if flags != 0 {
				time.Sleep(200 * time.Microsecond)
			}
		default:
			return fmt.Errorf("receive: %w", err)
		}
	}
}

// decode returns a frame's VLAN (0 if untagged), type and contents.
func decode(frame, oob []byte) (int, uint16, []byte, bool) {
	if len(frame) < 14 {
		return 0, 0, nil, false
	}
	vlan := vlanFromAuxdata(oob)
	kind, body := binary.BigEndian.Uint16(frame[12:]), frame[14:]
	if kind == etherVLAN && len(body) >= 4 { // a driver that leaves the tag in the frame
		vlan = int(binary.BigEndian.Uint16(body) & 0x0fff)
		kind, body = binary.BigEndian.Uint16(body[2:]), body[4:]
	}
	return vlan, kind, body, true
}

func parse(frame, oob []byte, mac net.HardwareAddr) (reply, bool) {
	vlan, kind, body, ok := decode(frame, oob)
	if !ok {
		return reply{}, false
	}
	if kind != etherARP || len(body) < arpLen || !bytes.Equal(body[:8], []byte{0, 1, 8, 0, 6, 4, 0, 2}) {
		return reply{}, false
	}
	if !bytes.Equal(body[18:24], mac) { // a reply to somebody else
		return reply{}, false
	}
	ip, _ := netip.AddrFromSlice(body[14:18])
	return reply{ip: ip, mac: net.HardwareAddr(body[8:14]).String(), vlan: vlan}, true
}

func vlanFromAuxdata(oob []byte) int {
	messages, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return 0
	}
	for _, m := range messages {
		if m.Header.Level != syscall.SOL_PACKET || m.Header.Type != packetAuxdata || len(m.Data) < auxdataLen {
			continue
		}
		if binary.NativeEndian.Uint32(m.Data)&statusVLANValid != 0 {
			return int(binary.NativeEndian.Uint16(m.Data[16:]) & 0x0fff)
		}
	}
	return 0
}
