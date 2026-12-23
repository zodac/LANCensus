// Package portscan finds open TCP ports by connecting to them.
package portscan

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	connections = 200 // at once, over every scan together
	timeout     = time.Second
)

// Scanner limits the connections of all its scans together.
type Scanner struct {
	slots chan struct{}
}

// New returns a Scanner.
func New() *Scanner {
	return &Scanner{slots: make(chan struct{}, connections)}
}

// Scan calls found for each open port from first to last, in no particular order and never twice at once. It stops early
// when the context ends.
func (s *Scanner) Scan(ctx context.Context, ip netip.Addr, first, last uint16, found func(port uint16)) error {
	var (
		group sync.WaitGroup
		lock  sync.Mutex
	)
	defer group.Wait()
	dialer := net.Dialer{Timeout: timeout}
	for port := int(first); port <= int(last); port++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case s.slots <- struct{}{}:
		}
		group.Go(func() {
			defer func() { <-s.slots }()
			connection, err := dialer.DialContext(ctx, "tcp4", netip.AddrPortFrom(ip, uint16(port)).String()) // #nosec G115 -- at most 65535
			if err != nil {
				return
			}
			_ = connection.Close()
			lock.Lock()
			defer lock.Unlock()
			found(uint16(port)) // #nosec G115 -- at most 65535
		})
	}
	return nil
}
