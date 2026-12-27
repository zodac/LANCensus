package portscan

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"
)

var loopback = netip.MustParseAddr("127.0.0.1")

func ignore(int) {}

func TestScan(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	open := netip.MustParseAddrPort(listener.Addr().String()).Port()

	for _, limits := range [][2]uint16{{open, open}, {open - 5, open}, {1, 65535}} {
		found := []uint16{}
		if err = New(t.Context()).Scan(t.Context(), loopback, limits[0], limits[1], func(p uint16) { found = append(found, p) }, ignore); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(found, open) {
			t.Errorf("%v: %d isn't in %v", limits, open, found)
		}
	}
}

func TestChecked(t *testing.T) {
	for _, test := range []struct {
		pause time.Duration
		want  []int
	}{{0, []int{1, 2, 3, 4, 5}}, {time.Hour, nil}} {
		scanner := New(t.Context())
		scanner.pause = test.pause
		var got []int
		if err := scanner.Scan(t.Context(), loopback, 1, 5, func(uint16) {}, func(ports int) { got = append(got, ports) }); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("every %s: got %v, want %v", test.pause, got, test.want)
		}
	}
}

func TestStop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := New(t.Context()).Scan(ctx, loopback, 1, 65535, func(uint16) {}, ignore); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestStopWithTheApp(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	open := netip.MustParseAddrPort(listener.Addr().String()).Port()
	app, stop := context.WithCancel(t.Context())
	defer stop()
	scanner := New(app)
	// The scan only goes on once it was told to stop
	err = scanner.Scan(t.Context(), loopback, open, open, func(uint16) {
		stop()
		time.Sleep(50 * time.Millisecond)
	}, ignore)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
