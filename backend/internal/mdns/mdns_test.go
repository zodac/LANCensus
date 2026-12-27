package mdns

import (
	"context"
	"net"
	"net/netip"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/untrusted"
)

var address = netip.MustParseAddr("192.168.1.20")

// record is an answer whose owner is the question's name, by a pointer to it.
func record(kind byte, value ...byte) []byte {
	return slices.Concat([]byte{0xC0, headerLength, 0, kind, 0x80, 1, 0, 0, 0, 120, 0, byte(len(value))}, value)
}

func reply(records ...[]byte) []byte {
	message := query(reverse(address))
	message[2], message[7] = 0x84, byte(len(records))
	return append(message, slices.Concat(records...)...)
}

func TestAnswer(t *testing.T) {
	iPad := []byte("\x04iPad\x05local\x00")
	other := query(reverse(netip.MustParseAddr("192.168.1.21")))
	other[7] = 1
	tests := map[string]struct {
		message []byte
		name    string
	}{
		"a name":                     {reply(record(typePointer, iPad...)), "iPad.local"},
		"after another record":       {reply(record(1, 1, 2, 3, 4), record(typePointer, iPad...)), "iPad.local"},
		"no answer":                  {reply(), ""},
		"another address":            {append(other, record(typePointer, iPad...)...), ""},
		"an empty name":              {reply(record(typePointer, 0)), ""},
		"a pointer to itself":        {reply(record(typePointer, 0xC0, byte(len(reply())+12))), ""},
		"a pointer past the end":     {reply(record(typePointer, 0xFF, 0xFF)), ""},
		"fewer answers than it says": {append(query(reverse(address))[:6], 0xFF, 0xFF, 0, 0, 0, 0), ""},
		"nothing":                    {nil, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := answer(test.message, reverse(address)).Host(); got != test.name {
				t.Errorf("got %q, not %q", got, test.name)
			}
		})
	}
}

func FuzzAnswer(f *testing.F) {
	f.Add(reply(record(typePointer, []byte("\x04iPad\x05local\x00")...)))
	f.Fuzz(func(_ *testing.T, message []byte) {
		answer(message, reverse(address)) // must neither panic nor go on for ever
	})
}

func TestOnlyTheDeviceNamesItself(t *testing.T) {
	loopback := netip.MustParseAddr("127.0.0.1")
	responder, err := new(net.ListenConfig).ListenPacket(t.Context(), "udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = responder.Close() }()
	stranger, err := new(net.ListenConfig).ListenPacket(t.Context(), "udp4", "127.0.0.2:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stranger.Close() }()
	go func() {
		buffer := make([]byte, largest)
		for {
			n, from, failure := responder.ReadFrom(buffer)
			if failure != nil {
				return
			}
			message := slices.Clone(buffer[:n])
			message[7] = 1
			_, _ = stranger.WriteTo(append(slices.Clone(message), record(typePointer, []byte("\x05wrong\x00")...)...), from)
			_, _ = responder.WriteTo(append(message, record(typePointer, []byte("\x05right\x05local\x00")...)...), from)
		}
	}()
	name, err := ask(t.Context(), loopback, netip.MustParseAddrPort(responder.LocalAddr().String()))
	if err != nil || name.Host() != "right.local" {
		t.Errorf("got %q and %v", name.Host(), err)
	}

	// The stranger's socket reads nothing, so nobody answers
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if name, err = ask(ctx, loopback, netip.MustParseAddrPort(stranger.LocalAddr().String())); err != nil || name != (untrusted.Text{}) {
		t.Errorf("got %q and %v without an answer", name.Host(), err)
	}
}

func TestADeviceCantKeepItBusy(t *testing.T) {
	responder, err := new(net.ListenConfig).ListenPacket(t.Context(), "udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = responder.Close() }()
	go func() {
		buffer := make([]byte, largest)
		_, from, failure := responder.ReadFrom(buffer)
		for failure == nil { // until the test closes it
			_, failure = responder.WriteTo(slices.Repeat([]byte{0xFF}, 60_000), from) // far more than it reads
			time.Sleep(time.Millisecond)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	name, err := ask(ctx, netip.MustParseAddr("127.0.0.1"), netip.MustParseAddrPort(responder.LocalAddr().String()))
	if err != nil || name != (untrusted.Text{}) || ctx.Err() != nil {
		t.Errorf("got %q and %v, and then %v", name.Host(), err, ctx.Err())
	}
}

// TestRealDevice asks the device at TEST_MDNS_DEVICE, such as a machine with Avahi.
func TestRealDevice(t *testing.T) {
	device := os.Getenv("TEST_MDNS_DEVICE")
	if device == "" {
		t.Skip("TEST_MDNS_DEVICE isn't set")
	}
	ip := netip.MustParseAddr(device)
	for name, to := range map[string]netip.AddrPort{"directly": netip.AddrPortFrom(ip, port), "by the group": group} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		found, err := ask(ctx, ip, to)
		cancel()
		if err != nil || found.Host() == "" {
			t.Errorf("%s: got %q and %v", name, found.Host(), err)
		}
		t.Logf("%s: %s", name, found.Host())
	}
}
