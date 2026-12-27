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
	pause       = time.Second // between two reports of how far a scan is
)

// Scanner limits the connections of all its scans together.
type Scanner struct {
	stopping <-chan struct{}
	slots    chan struct{}
	pause    time.Duration
}

// New returns a Scanner. When the context ends, so does every scan, as one can take longer than the app has to stop.
func New(ctx context.Context) *Scanner {
	return &Scanner{stopping: ctx.Done(), slots: make(chan struct{}, connections), pause: pause}
}

// Scan calls found for each open port from first to last, in no particular order, and now and then checked with how many
// ports are done. It never makes two calls at once. It stops early with an error when the context ends, or the Scanner's own.
func (s *Scanner) Scan(ctx context.Context, ip netip.Addr, first, last uint16, found func(port uint16), checked func(ports int)) error {
	var (
		group    sync.WaitGroup
		lock     sync.Mutex
		done     int
		reported = time.Now()
	)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer group.Wait()
	go func() {
		select {
		case <-s.stopping:
			cancel()
		case <-ctx.Done():
		}
	}()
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
			if err == nil {
				_ = connection.Close()
			}
			lock.Lock()
			defer lock.Unlock()
			if err == nil {
				found(uint16(port)) // #nosec G115 -- at most 65535
			}
			done++
			if time.Since(reported) >= s.pause {
				reported = time.Now()
				checked(done)
			}
		})
	}
	group.Wait()
	return ctx.Err() // the last connections may have been cut off
}
