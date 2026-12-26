// Package arp finds the devices on a network by asking for each address with ARP, over a raw socket. It needs only the
// NET_RAW capability.
package arp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"syscall"
	"time"
)

const (
	etherARP       = 0x0806
	etherWake      = 0x0842
	minimumFrame   = 60
	headerLength   = 14
	arpLength      = 28
	receiveTimeout = 20 * time.Millisecond
)

var (
	broadcast = net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}

	// arpStart is how ARP for IPv4 over Ethernet begins, up to its operation.
	arpStart = []byte{0, 1, 8, 0, 6, 4}
)

func networkOrder(v uint16) uint16 { return v<<8 | v>>8 }

// open returns a raw socket that sends on one interface, and receives frames of one type from it.
func open(ifi *net.Interface, protocol uint16) (int, *syscall.SockaddrLinklayer, error) {
	// Protocol 0 receives nothing until bind, so no frame from another interface gets in first
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, syscall.EPERM) {
			return 0, nil, errors.New("no permission for raw sockets: the container needs the NET_RAW capability, " +
				"and may have to run without no-new-privileges")
		}
		return 0, nil, fmt.Errorf("open a raw socket: %w", err)
	}
	address := &syscall.SockaddrLinklayer{Protocol: networkOrder(protocol), Ifindex: ifi.Index}
	timeout := syscall.NsecToTimeval(receiveTimeout.Nanoseconds())
	if err = errors.Join(syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &timeout), syscall.Bind(fd, address)); err != nil {
		_ = syscall.Close(fd)
		return 0, nil, fmt.Errorf("prepare a raw socket: %w", err)
	}
	return fd, address, nil
}

func ethernet(destination, source net.HardwareAddr, protocol uint16, body []byte) []byte {
	frame := slices.Concat([]byte(destination), []byte(source))
	frame = binary.BigEndian.AppendUint16(frame, protocol)
	frame = append(frame, body...)
	return append(frame, make([]byte, max(0, minimumFrame-len(frame)))...)
}

// request builds a broadcast that asks which device has an address.
func request(mac net.HardwareAddr, sender, target netip.Addr) []byte {
	body := slices.Concat(arpStart, []byte{0, 1}, []byte(mac), sender.AsSlice(), make([]byte, 6), target.AsSlice())
	return ethernet(broadcast, mac, etherARP, body)
}

// reply reads an answer that was sent to mac.
func reply(frame []byte, mac net.HardwareAddr) (Reply, bool) {
	if len(frame) < headerLength+arpLength || binary.BigEndian.Uint16(frame[12:]) != etherARP {
		return Reply{}, false
	}
	body := frame[headerLength:]
	if !slices.Equal(body[:6], arpStart) || binary.BigEndian.Uint16(body[6:]) != 2 || !slices.Equal(body[18:24], mac) {
		return Reply{}, false
	}
	sender := net.HardwareAddr(slices.Clone(body[8:14]))
	if !ValidMAC(sender) {
		return Reply{}, false
	}
	ip, _ := netip.AddrFromSlice(body[14:18])
	return Reply{MAC: sender, IP: ip}, true
}

// ValidMAC tells whether an address can belong to one device: not a group's, and not all zero.
func ValidMAC(mac net.HardwareAddr) bool {
	return len(mac) == 6 && mac[0]&1 == 0 && !slices.Equal(mac, make([]byte, 6))
}

// Wake broadcasts a Wake-on-LAN packet for a MAC address on an interface.
func Wake(interfaceName string, mac net.HardwareAddr) error {
	ifi, err := usable(interfaceName)
	if err != nil {
		return err
	}
	fd, address, err := open(ifi, etherWake)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(fd) }()
	if err = syscall.Sendto(fd, wakeFrame(ifi.HardwareAddr, mac), 0, address); err != nil {
		return fmt.Errorf("send on %s: %w", interfaceName, err)
	}
	return nil
}

// wakeFrame holds six bytes of ones, then the address sixteen times.
func wakeFrame(source, mac net.HardwareAddr) []byte {
	return ethernet(broadcast, source, etherWake, slices.Concat([]byte(broadcast), slices.Repeat([]byte(mac), 16)))
}
