package arp

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

var (
	ours   = net.HardwareAddr{2, 0, 0, 0, 0, 1}
	theirs = net.HardwareAddr{2, 0, 0, 0, 0, 2}
	ip1    = netip.MustParseAddr("192.168.1.1")
	ip2    = netip.MustParseAddr("192.168.1.2")
)

func TestRequest(t *testing.T) {
	want := append([]byte{
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 2, 0, 0, 0, 0, 1, 0x08, 0x06, // Ethernet
		0, 1, 8, 0, 6, 4, 0, 1, // a request
		2, 0, 0, 0, 0, 1, 192, 168, 1, 1, // sender
		0, 0, 0, 0, 0, 0, 192, 168, 1, 2, // target
	}, make([]byte, 18)...)
	if got := request(ours, ip1, ip2); !bytes.Equal(got, want) {
		t.Errorf("got  %x\nwant %x", got, want)
	}
}

func answer(from net.HardwareAddr, ip netip.Addr, to net.HardwareAddr) []byte {
	return ethernet(to, from, etherARP, slices.Concat(arpStart, []byte{0, 2}, []byte(from), ip.AsSlice(), []byte(to), ip1.AsSlice()))
}

func TestReply(t *testing.T) {
	valid := answer(theirs, ip2, ours)
	if r, ok := reply(valid, ours); !ok || r.MAC.String() != theirs.String() || r.IP != ip2 {
		t.Errorf("got %v, %t", r, ok)
	}
	for name, frame := range map[string][]byte{
		"empty":          {},
		"cut off":        valid[:headerLength+arpLength-1],
		"a request":      request(theirs, ip2, ip1),
		"another's":      answer(theirs, ip2, net.HardwareAddr{2, 0, 0, 0, 0, 9}),
		"a group's MAC":  answer(broadcast, ip2, ours),
		"no MAC":         answer(make([]byte, 6), ip2, ours),
		"another type":   ethernet(ours, theirs, 0x0800, valid[headerLength:]),
		"not about IPv4": ethernet(ours, theirs, etherARP, append([]byte{0, 1, 0x86, 0xdd}, valid[headerLength+4:]...)),
	} {
		if r, ok := reply(frame, ours); ok {
			t.Errorf("%s was accepted: %v", name, r)
		}
	}
}

func TestWakeFrame(t *testing.T) {
	frame := wakeFrame(ours, theirs)
	if len(frame) != headerLength+6+16*6 || !bytes.Equal(frame[14:20], broadcast) || bytes.Count(frame, theirs) != 16 {
		t.Errorf("got %x", frame)
	}
}

func TestHosts(t *testing.T) {
	for subnet, want := range map[string]int{"192.168.1.0/24": 254, "10.0.0.0/16": 65_534, "10.0.0.0/31": 2, "10.0.0.7/32": 1} {
		if got := len(hosts(netip.MustParsePrefix(subnet))); got != want {
			t.Errorf("%s: %d addresses, want %d", subnet, got, want)
		}
	}
}

func TestSender(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("10.0.0.5/8"), netip.MustParsePrefix("192.168.1.1/24")}
	if got := sender(own, netip.MustParsePrefix("192.168.1.0/24")); got != ip1 {
		t.Errorf("got %s", got)
	}
	if got := sender(own, netip.MustParsePrefix("192.168.5.0/24")); got.String() != "0.0.0.0" {
		t.Errorf("got %s outside the subnet", got)
	}
}

func TestItself(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("10.0.0.5/24"), netip.MustParsePrefix("192.168.1.5/24")}
	got := itself(theirs, own, netip.MustParsePrefix("192.168.1.0/24"))
	if len(got) != 1 || got[0].IP != netip.MustParseAddr("192.168.1.5") || !slices.Equal(got[0].MAC, theirs) {
		t.Errorf("got %v", got)
	}
	if got = itself(theirs, own, netip.MustParsePrefix("172.16.0.0/24")); len(got) != 0 {
		t.Errorf("got %v in a subnet without an address", got)
	}
}

func TestDefaultInterface(t *testing.T) {
	routes := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
		"wlan0\t00000000\t0101A8C0\t0003\t0\t0\t600\t00000000\t0\t0\t0\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"docker0\t000011AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n"
	if got, err := defaultInterface(routes); err != nil || got != "eth0" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := defaultInterface("Iface\n"); err == nil {
		t.Error("found a default route in nothing")
	}
}

func TestUnusableInterface(t *testing.T) {
	for _, name := range []string{"nonexistent0", "lo"} {
		if _, err := (Scanner{}).Scan(t.Context(), Target{name, netip.MustParsePrefix("127.0.0.0/30")}); err == nil {
			t.Errorf("scanned %s", name)
		}
	}
}

// TestRealNetwork needs NET_RAW, and a neighbour at the address in TEST_NEIGHBOUR. The gate runs it in a container.
func TestRealNetwork(t *testing.T) {
	address := os.Getenv("TEST_NEIGHBOUR")
	if address == "" {
		t.Skip("TEST_NEIGHBOUR isn't set: run .github/scripts/lint_and_tests.sh network")
	}
	neighbour := netip.MustParseAddr(address)
	name, err := (Scanner{}).DefaultInterface()
	if err != nil {
		t.Fatal(err)
	}
	subnets, err := (Scanner{}).Subnets(name)
	if err != nil || len(subnets) != 1 || !subnets[0].Contains(neighbour) {
		t.Fatalf("subnets %v, error %v", subnets, err)
	}

	replies, err := (Scanner{}).Scan(t.Context(), Target{name, subnets[0]})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(replies, func(r Reply) bool { return r.IP == neighbour }) {
		t.Errorf("%s isn't in %v", neighbour, replies)
	}
	ifi, err := usable(name)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(replies, func(r Reply) bool { return slices.Equal(r.MAC, ifi.HardwareAddr) }) {
		t.Errorf("this machine isn't in %v", replies)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err = (Scanner{}).Scan(ctx, Target{name, subnets[0]}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a cancelled scan gave %v", err)
	}

	// A socket for every type of frame also sees what this machine sends
	fd, _, err := open(ifi, syscall.ETH_P_ALL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(fd) }()
	if err = Wake(name, theirs); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 2048)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		n, _, err := syscall.Recvfrom(fd, buffer, 0)
		if err == nil && bytes.Equal(buffer[:n], wakeFrame(ifi.HardwareAddr, theirs)) {
			return
		}
	}
	t.Error("the Wake-on-LAN packet wasn't sent")
}

// flood returns a session whose socket gets the frames that next returns, until the test ends.
func flood(t *testing.T, subnet string, next func(i int) []byte) *session {
	t.Helper()
	sockets, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				_ = syscall.Sendto(sockets[1], next(i), syscall.MSG_DONTWAIT, nil)
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		_ = errors.Join(syscall.Close(sockets[0]), syscall.Close(sockets[1]))
	})
	return newSession(sockets[0], ours, netip.MustParsePrefix(subnet))
}

func TestFalseAnswers(t *testing.T) {
	mac := func(i int) net.HardwareAddr { return net.HardwareAddr{2, 1, 0, byte(i >> 16), byte(i >> 8), byte(i)} }
	for want, next := range map[string]func(i int) []byte{
		"claim the address 192.168.1.2": func(i int) []byte { return answer(mac(i), ip2, ours) },
		"more than 256 devices answered": func(i int) []byte {
			return answer(mac(i), netip.AddrFrom4([4]byte{192, 168, 1, byte(i)}), ours)
		},
	} {
		s := flood(t, "192.168.1.0/24", next)
		if err := s.receive(t.Context(), time.Now().Add(5*time.Second)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestSharedAddress(t *testing.T) {
	s := newSession(0, ours, netip.MustParsePrefix("192.168.1.0/24"))
	for range 3 { // each round can bring the same answers again
		for i := range macsPerAddress {
			if err := s.add(Reply{MAC: net.HardwareAddr{2, 1, 0, 0, 0, byte(i)}, IP: ip2}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(s.found) != macsPerAddress {
		t.Errorf("found %d", len(s.found))
	}
}

func TestEndlessAnswers(t *testing.T) {
	s := flood(t, "192.168.1.0/24", func(int) []byte { return answer(theirs, ip2, ours) })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := s.receive(ctx, time.Now().Add(perRequest)); err != nil {
		t.Errorf("it didn't stop by itself: %v", err)
	}
}

func TestUnreadableAddressesAreAnError(t *testing.T) {
	if own, err := addresses(nil); err == nil {
		t.Errorf("got %v without an error", own)
	}
}

// FuzzReply feeds the parser what anybody on the network could send.
func FuzzReply(f *testing.F) {
	f.Add([]byte{})
	f.Add(answer(theirs, ip2, ours))
	f.Add(request(theirs, ip2, ip1))
	f.Add(answer(theirs, ip2, ours)[:headerLength+arpLength-1])
	f.Fuzz(func(t *testing.T, frame []byte) {
		if r, ok := reply(frame, ours); ok && (!ValidMAC(r.MAC) || !r.IP.Is4()) {
			t.Errorf("accepted %v from %x", r, frame)
		}
	})
}
