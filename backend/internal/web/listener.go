package web

import (
	"net"
	"sync"
	"time"
)

const (
	mostConnections = 512         // at once. Further ones wait, so that strangers can't use up the memory
	stalledAfter    = time.Minute // for a browser that takes nothing of an answer
	largestWrite    = 64 << 10    // what a browser has that long to take
)

// limitedListener has at most so many connections open at once, and closes those that stall. A server's own WriteTimeout is
// for a whole answer, and would also end a long one, such as a port scan's.
type limitedListener struct {
	net.Listener

	slots   chan struct{}
	stalled time.Duration
	closed  chan struct{}
	close   func() error
}

func limitConnections(listener net.Listener, most int, stalled time.Duration) *limitedListener {
	closed := make(chan struct{})
	return &limitedListener{
		Listener: listener, slots: make(chan struct{}, most), stalled: stalled, closed: closed,
		close: sync.OnceValue(func() error {
			close(closed)
			return listener.Close()
		}),
	}
}

func (l *limitedListener) Accept() (net.Conn, error) {
	select {
	case l.slots <- struct{}{}:
	case <-l.closed:
		return nil, net.ErrClosed
	}
	connection, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err //nolint:wrapcheck // the server looks at what kind of error it is
	}
	return &limitedConnection{Conn: connection, stalled: l.stalled, free: sync.OnceFunc(func() { <-l.slots })}, nil
}

func (l *limitedListener) Close() error { return l.close() }

type limitedConnection struct {
	net.Conn

	stalled time.Duration
	free    func()
}

// Write sends in parts, each with its own time limit, so that a slow connection can still fetch something large.
func (c *limitedConnection) Write(content []byte) (int, error) {
	sent := 0
	for {
		part := content[sent:min(len(content), sent+largestWrite)]
		if err := c.SetWriteDeadline(time.Now().Add(c.stalled)); err != nil {
			return sent, err //nolint:wrapcheck // as the connection itself would
		}
		n, err := c.Conn.Write(part)
		sent += n
		if err != nil || sent == len(content) {
			return sent, err //nolint:wrapcheck // as above
		}
	}
}

// CloseWrite lets the server end a connection without cutting off its last answer, as it does with a plain TCP connection.
func (c *limitedConnection) CloseWrite() error {
	if tcp, ok := c.Conn.(*net.TCPConn); ok {
		return tcp.CloseWrite() //nolint:wrapcheck // as above
	}
	return nil
}

func (c *limitedConnection) Close() error {
	defer c.free()
	return c.Conn.Close() //nolint:wrapcheck // as above
}
