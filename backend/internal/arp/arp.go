package arp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	rounds       = 2 // a sleeping phone often misses the first
	perRequest   = time.Millisecond
	afterRound   = time.Second
	smallestBits = 16

	// Limits on what a scan believes, or one device that makes up answers could fill the memory and the database.
	macsPerAddress = 4    // two devices can be set to one address by mistake
	fewestMACs     = 16   // allowed in even the smallest subnet
	lateFrames     = 1000 // read after a deadline. More than the socket's buffer holds, so all that were waiting then
)

// Target is a subnet to scan on an interface.
type Target struct {
	Interface string
	Subnet    netip.Prefix
}

// String is how a target is stored, and is also how ADDITIONAL_SUBNETS_TO_SCAN writes it. Without a subnet it is only the interface.
func (t Target) String() string {
	if !t.Subnet.IsValid() {
		return t.Interface
	}
	return t.Interface + ":" + t.Subnet.String()
}

// Duration is about how long a scan of the target takes.
func (t Target) Duration() time.Duration {
	if !t.Subnet.IsValid() {
		return 0
	}
	return rounds * (time.Duration(1<<(32-t.Subnet.Bits()))*perRequest + afterRound)
}

// Reply is a device's answer.
type Reply struct {
	MAC net.HardwareAddr
	IP  netip.Addr
}

// Scanner scans real networks.
type Scanner struct{}

// DefaultInterface returns the interface of the default route, or the one with the lowest metric if there are several.
func (Scanner) DefaultInterface() (string, error) {
	routes, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return "", fmt.Errorf("read the routes: %w", err)
	}
	return defaultInterface(string(routes))
}

func defaultInterface(routes string) (string, error) {
	best, bestMetric := "", 0
	for line := range strings.Lines(routes) {
		f := strings.Fields(line) // Iface Destination Gateway Flags RefCnt Use Metric Mask ...
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		if metric, err := strconv.Atoi(f[6]); err == nil && (best == "" || metric < bestMetric) {
			best, bestMetric = f[0], metric
		}
	}
	if best == "" {
		return "", errors.New("this machine has no default route, which would show its main network: " +
			"name the interface to scan in NETWORK_INTERFACES_TO_SCAN")
	}
	return best, nil
}

// Subnets returns the subnets that the machine has an address in, on an interface.
func (Scanner) Subnets(interfaceName string) ([]netip.Prefix, error) {
	ifi, err := usable(interfaceName)
	if err != nil {
		return nil, err
	}
	owned, err := addresses(ifi)
	if err != nil {
		return nil, err
	}
	subnets := []netip.Prefix{}
	for _, own := range owned {
		subnet := own.Masked()
		if own.Addr().IsLinkLocalUnicast() || slices.Contains(subnets, subnet) {
			continue
		}
		if subnet.Bits() < smallestBits {
			return nil, fmt.Errorf("%s is too large to scan: the largest is a /%d. Name a smaller part of it in ADDITIONAL_SUBNETS_TO_SCAN",
				subnet, smallestBits)
		}
		subnets = append(subnets, subnet)
	}
	if len(subnets) == 0 {
		return nil, fmt.Errorf("%s has no IPv4 address", interfaceName)
	}
	return subnets, nil
}

// usable returns an interface that is connected. A scan on one with its cable out sends without an error and hears nothing,
// which would look as if every device had left.
func usable(name string) (*net.Interface, error) {
	ifi, err := net.InterfaceByName(name)
	if err != nil {
		return nil, fmt.Errorf("can't find the interface %s: %w", name, err)
	}
	if len(ifi.HardwareAddr) != 6 {
		return nil, fmt.Errorf("%s isn't an Ethernet or Wi-Fi interface", name)
	}
	if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagRunning == 0 {
		return nil, fmt.Errorf("%s is down or not connected", name)
	}
	return ifi, nil
}

// addresses returns an interface's own IPv4 addresses.
func addresses(ifi *net.Interface) ([]netip.Prefix, error) {
	all, err := ifi.Addrs()
	if err != nil {
		return nil, fmt.Errorf("read this machine's addresses: %w", err)
	}
	prefixes := []netip.Prefix{}
	for _, address := range all {
		if p, err := netip.ParsePrefix(address.String()); err == nil && p.Addr().Is4() {
			prefixes = append(prefixes, p)
		}
	}
	return prefixes, nil
}

// sender is the machine's own address in the subnet. Without one it is 0.0.0.0, as some devices ignore a sender from outside
// their subnet.
func sender(own []netip.Prefix, subnet netip.Prefix) netip.Addr {
	for _, p := range own {
		if subnet.Contains(p.Addr()) {
			return p.Addr()
		}
	}
	return netip.IPv4Unspecified()
}

// itself is this machine's part of a scan's result, as nothing answers its own requests.
func itself(mac net.HardwareAddr, own []netip.Prefix, subnet netip.Prefix) []Reply {
	replies := []Reply{}
	for _, p := range own {
		if subnet.Contains(p.Addr()) {
			replies = append(replies, Reply{MAC: mac, IP: p.Addr()})
		}
	}
	return replies
}

// hosts lists a subnet's addresses, without the two that no device can have.
func hosts(subnet netip.Prefix) []netip.Addr {
	all := []netip.Addr{}
	for ip := subnet.Masked().Addr(); subnet.Contains(ip); ip = ip.Next() {
		all = append(all, ip)
	}
	if subnet.Bits() < 31 {
		return all[1 : len(all)-1]
	}
	return all
}

// Scan asks for every address of a target, and returns each answer once, and this machine's own addresses there.
func (Scanner) Scan(ctx context.Context, target Target) ([]Reply, error) {
	ifi, err := usable(target.Interface)
	if err != nil {
		return nil, err
	}
	own, err := addresses(ifi) // without them, this machine would seem to have missed the scan
	if err != nil {
		return nil, err
	}
	fd, address, err := open(ifi, etherARP)
	if err != nil {
		return nil, err
	}
	defer func() { _ = syscall.Close(fd) }()

	s := newSession(fd, ifi.HardwareAddr, target.Subnet)
	from := sender(own, target.Subnet)
	for range rounds {
		if err = s.askAll(ctx, target.Interface, from, address); err != nil {
			return nil, err
		}
	}
	// It may have been unplugged halfway
	if _, err = usable(target.Interface); err != nil {
		return nil, err
	}
	replies := itself(ifi.HardwareAddr, own, target.Subnet)
	for _, r := range s.found {
		replies = append(replies, r)
	}
	return replies, nil
}

// send waits if the network card's queue is full.
func send(fd int, frame []byte, address *syscall.SockaddrLinklayer) error {
	for attempt := 0; ; attempt++ {
		err := syscall.Sendto(fd, frame, 0, address)
		if !errors.Is(err, syscall.ENOBUFS) || attempt == 100 {
			return err
		}
		time.Sleep(perRequest)
	}
}

type session struct {
	fd       int
	mac      net.HardwareAddr
	subnet   netip.Prefix
	found    map[string]Reply   // by MAC and IP
	answers  map[netip.Addr]int // MACs that claim each address
	macs     map[string]bool
	mostMACs int
}

func newSession(fd int, mac net.HardwareAddr, subnet netip.Prefix) *session {
	return &session{
		fd: fd, mac: mac, subnet: subnet, found: map[string]Reply{}, answers: map[netip.Addr]int{}, macs: map[string]bool{},
		mostMACs: max(fewestMACs, 1<<(32-subnet.Bits())),
	}
}

// add keeps an answer. Impossibly many mean that somebody makes them up, and then none of the scan can be trusted.
func (s *session) add(r Reply) error {
	mac := r.MAC.String()
	key := mac + r.IP.String()
	if _, known := s.found[key]; known {
		return nil
	}
	if s.answers[r.IP] == macsPerAddress {
		return fmt.Errorf("more than %d devices claim the address %s, so something on the network sends false answers", macsPerAddress, r.IP)
	}
	if !s.macs[mac] && len(s.macs) == s.mostMACs {
		return fmt.Errorf("more than %d devices answered in %s, so something on the network sends false answers", s.mostMACs, s.subnet)
	}
	s.found[key], s.macs[mac] = r, true
	s.answers[r.IP]++
	return nil
}

// askAll sends a request to every address that hasn't answered yet, and collects the answers.
func (s *session) askAll(ctx context.Context, interfaceName string, from netip.Addr, address *syscall.SockaddrLinklayer) error {
	for _, ip := range hosts(s.subnet) {
		if s.answers[ip] > 0 {
			continue
		}
		if err := send(s.fd, request(s.mac, from, ip), address); err != nil {
			return fmt.Errorf("send on %s: %w", interfaceName, err)
		}
		if err := s.receive(ctx, time.Now().Add(perRequest)); err != nil {
			return err
		}
	}
	return s.receive(ctx, time.Now().Add(afterRound))
}

// receive collects answers until the deadline, and always reads the ones already waiting, but no endless stream of them.
func (s *session) receive(ctx context.Context, deadline time.Time) error {
	buffer := make([]byte, 2048)
	for late := 0; late < lateFrames; {
		if err := ctx.Err(); err != nil {
			return err
		}
		flags := 0
		if time.Until(deadline) < receiveTimeout {
			flags = syscall.MSG_DONTWAIT
		}
		received, err := s.receiveOne(buffer, flags)
		if err != nil {
			return err
		}
		over := !time.Now().Before(deadline)
		switch {
		case over && received:
			late++
		case over:
			return nil
		case !received && flags != 0:
			time.Sleep(perRequest / 5)
		}
	}
	return nil
}

// receiveOne reads one frame and keeps it if it is an answer. It tells whether there was a frame.
func (s *session) receiveOne(buffer []byte, flags int) (bool, error) {
	n, _, err := syscall.Recvfrom(s.fd, buffer, flags)
	if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EINTR) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("receive: %w", err)
	}
	if r, ok := reply(buffer[:n], s.mac); ok && s.subnet.Contains(r.IP) {
		return true, s.add(r)
	}
	return true, nil
}
