// Package mdns asks a device itself for its name, by multicast DNS. Most home routers don't know the names that DNS would need.
package mdns

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	port         = 5353
	multicastTTL = 255 // what the standard asks for. The group's address never leaves the network
	headerLength = 12
	recordLength = 10 // a record's type, class, lifetime and size, after its name
	largest      = 9000
	longestLabel = 63
	mostLabels   = 128
	mostAnswers  = 20 // of one device to one question, so that it can't keep this busy
	typePointer  = 12
	classIN      = 1
)

var (
	group = netip.AddrPortFrom(netip.AddrFrom4([4]byte{224, 0, 0, 251}), port)

	errMalformed = errors.New("malformed message")
)

// Lookup asks the device at an address for its name, until the context ends. It returns nothing if there is no answer. The question goes to
// the device and to the mDNS group at the same time, as some devices only answer one of them.
func Lookup(ctx context.Context, ip netip.Addr) (untrusted.Text, error) {
	return ask(ctx, ip, netip.AddrPortFrom(ip, port), group)
}

func ask(ctx context.Context, ip netip.Addr, to ...netip.AddrPort) (untrusted.Text, error) {
	local, err := localAddress(ctx, ip)
	if err != nil {
		return untrusted.Text{}, err
	}
	config := net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) (err error) {
		return errors.Join(raw.Control(func(fd uintptr) {
			err = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, multicastTTL)
		}), err)
	}}
	// Linux sends to the group from the interface that has this address
	connection, err := config.ListenPacket(ctx, "udp4", netip.AddrPortFrom(local, 0).String())
	if err != nil {
		return untrusted.Text{}, fmt.Errorf("open a socket: %w", err)
	}
	defer func() { _ = connection.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = connection.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	question := reverse(ip)
	message := query(question)
	var failures []error
	for _, one := range to {
		if _, err = connection.WriteTo(message, net.UDPAddrFromAddrPort(one)); err != nil {
			failures = append(failures, fmt.Errorf("ask %s: %w", one, err))
		}
	}
	if len(failures) == len(to) {
		return untrusted.Text{}, errors.Join(failures...)
	}
	return receive(connection, ip, question)
}

// receive waits for the device's answer until the connection's deadline.
func receive(connection net.PacketConn, ip netip.Addr, question []string) (untrusted.Text, error) {
	buffer := make([]byte, largest) // what is longer is cut off
	for answers := 0; answers < mostAnswers; {
		n, source, err := connection.ReadFrom(buffer)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return untrusted.Text{}, nil // most devices just don't answer
		}
		if err != nil {
			return untrusted.Text{}, fmt.Errorf("receive an answer: %w", err)
		}
		// Only the device may name itself
		if from, ok := source.(*net.UDPAddr); !ok || from.AddrPort().Addr().Unmap() != ip {
			continue
		}
		answers++
		if name := answer(buffer[:n], question); name != (untrusted.Text{}) {
			return name, nil
		}
	}
	return untrusted.Text{}, nil
}

// localAddress returns the address that this machine uses to reach another. It sends nothing.
func localAddress(ctx context.Context, ip netip.Addr) (netip.Addr, error) {
	connection, err := new(net.Dialer).DialContext(ctx, "udp4", netip.AddrPortFrom(ip, port).String())
	if err != nil {
		return netip.Addr{}, fmt.Errorf("find the way to %s: %w", ip, err)
	}
	defer func() { _ = connection.Close() }()
	local, ok := connection.LocalAddr().(*net.UDPAddr)
	if !ok {
		return netip.Addr{}, fmt.Errorf("find the way to %s: no address", ip)
	}
	return local.AddrPort().Addr().Unmap(), nil
}

// reverse returns the labels of the name that stands for an address, such as 4.3.2.1.in-addr.arpa.
func reverse(ip netip.Addr) []string {
	labels := strings.Split(ip.String(), ".")
	slices.Reverse(labels)
	return append(labels, "in-addr", "arpa")
}

// query asks for the name of an address. The question comes from another port than 5353, so the answer comes straight back.
func query(question []string) []byte {
	message := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0} // one question
	for _, label := range question {
		message = fmt.Appendf(message, "%c%s", len(label), label) // all are short, so the length is one byte
	}
	message = append(message, 0)
	message = binary.BigEndian.AppendUint16(message, typePointer)
	return binary.BigEndian.AppendUint16(message, classIN)
}

// answer finds the name in a message, or nothing if it has none.
func answer(message []byte, question []string) untrusted.Text {
	if len(message) < headerLength {
		return untrusted.Text{}
	}
	questions, answers := binary.BigEndian.Uint16(message[4:]), binary.BigEndian.Uint16(message[6:])
	at := headerLength
	for range questions {
		_, end, err := labels(message, at)
		if err != nil {
			return untrusted.Text{}
		}
		at = end + 4 // its type and class
	}
	for range answers {
		owner, end, err := labels(message, at)
		if err != nil || end+recordLength > len(message) {
			return untrusted.Text{}
		}
		at = end + recordLength
		if binary.BigEndian.Uint16(message[end:]) == typePointer && strings.EqualFold(strings.Join(owner, "."), strings.Join(question, ".")) {
			value, _, err := labels(message, at)
			if err == nil && len(value) > 0 {
				return untrusted.New(strings.Join(value, "."))
			}
		}
		at += int(binary.BigEndian.Uint16(message[end+8:]))
	}
	return untrusted.Text{}
}

// labels reads the name at a place in a message, and returns where it ends. A name can go on at an earlier place, so one that points at
// itself would never end.
func labels(message []byte, at int) ([]string, int, error) {
	var found []string
	end := 0
	for range mostLabels {
		if at >= len(message) {
			return nil, 0, errMalformed
		}
		size := int(message[at])
		switch {
		case size == 0:
			if end == 0 {
				end = at + 1
			}
			return found, end, nil
		case size >= 0xC0:
			if at+1 >= len(message) {
				return nil, 0, errMalformed
			}
			if end == 0 {
				end = at + 2
			}
			at = (size&0x3F)<<8 | int(message[at+1])
		case size > longestLabel || at+1+size > len(message):
			return nil, 0, errMalformed
		default:
			found = append(found, string(message[at+1:at+1+size]))
			at += 1 + size
		}
	}
	return nil, 0, errMalformed
}
