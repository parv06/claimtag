package broker

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"claimtag/internal/identity"
)

const (
	// maxConns is how many connections a broker holds open at one time.
	// The service has other work that needs file descriptors: its own
	// socket, the vault's file, the log.
	maxConns = 512
	// lookups is how many callers are looked up at one time. A lookup
	// reads the kernel's socket table and then the open files of this
	// user's processes.
	lookups = 16
)

// A knownConn is a connection whose caller was looked up and is the owner.
type knownConn struct {
	net.Conn
	info    peerInfo
	once    sync.Once
	release func()
}

func (c *knownConn) Close() error {
	c.once.Do(c.release)
	return c.Conn.Close()
}

// knownListener stands between the port and the HTTP server. For every new
// connection it finds out who is at the other end, and it does so away from
// the loop that takes connections: a slow lookup must not keep the next
// caller waiting. A connection that is not the owner's is answered and
// closed there and then, before a byte of it is read; it never reaches the
// HTTP server.
type knownListener struct {
	net.Listener
	local  *net.TCPAddr
	uid    int
	ready  chan net.Conn
	done   chan struct{}
	once   sync.Once
	conns  chan struct{} // one token for every open connection
	looks  chan struct{} // one token for every lookup under way
	lookup func(remote, local *net.TCPAddr) (identity.Peer, bool)
	// stranger is told about a caller that is not the owner and returns
	// the sentence to answer with.
	stranger func(peer identity.Peer, found bool) string
}

// lookupCaller finds out who is at the other end of a connection to a
// broker. A broker reads it once, at its start. Tests replace it.
var lookupCaller = identity.FromLoopbackTCP

func newKnownListener(ln net.Listener, local *net.TCPAddr, uid, max int, stranger func(identity.Peer, bool) string) *knownListener {
	if max <= 0 {
		max = maxConns
	}
	return &knownListener{Listener: ln, local: local, uid: uid, ready: make(chan net.Conn), done: make(chan struct{}),
		conns: make(chan struct{}, max), looks: make(chan struct{}, lookups),
		lookup: lookupCaller, stranger: stranger}
}

// acceptLoop calls take for every connection until the listener is closed.
// An error that is not the listener's end (no file descriptors left, for
// one) is waited out: a broker that stopped listening for good after one
// bad moment would be found out only by the next program that needs it.
func acceptLoop(ln net.Listener, take func(net.Conn)) {
	wait := 5 * time.Millisecond
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(wait)
			if wait < time.Second {
				wait *= 2
			}
			continue
		}
		wait = 5 * time.Millisecond
		take(c)
	}
}

func (l *knownListener) run() {
	acceptLoop(l.Listener, func(c net.Conn) {
		select {
		case l.conns <- struct{}{}:
			go l.identify(&knownConn{Conn: c, release: func() { <-l.conns }})
		default:
			answerAndClose(c, http.StatusServiceUnavailable, "too many connections are open")
		}
	})
}

func (l *knownListener) identify(c *knownConn) {
	select {
	case l.looks <- struct{}{}:
	case <-l.done:
		c.Close()
		return
	}
	c.info = peerInfo{peer: identity.Peer{UID: -1, GID: -1}}
	if local, ok := c.Conn.(*net.UnixConn); ok {
		peer, err := identity.FromConn(local)
		if err == nil {
			c.info = peerInfo{peer: peer, found: true, socket: true}
		}
	} else if remote, ok := c.RemoteAddr().(*net.TCPAddr); ok {
		c.info.peer, c.info.found = l.lookup(remote, l.local)
	}
	<-l.looks
	if !c.info.found || c.info.peer.UID != l.uid {
		answerAndClose(c, http.StatusForbidden, l.stranger(c.info.peer, c.info.found))
		return
	}
	select {
	case l.ready <- c:
	case <-l.done:
		c.Close()
	}
}

// Accept hands the HTTP server the next connection of the owner.
func (l *knownListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ready:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *knownListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.Listener.Close()
}

// answerAndClose refuses a connection without reading from it.
func answerAndClose(c net.Conn, status int, reason string) {
	body, _ := json.Marshal(map[string]string{"error": "claimtag broker: " + reason})
	c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: application/json\r\nX-Claimtag-Refused: 1\r\nConnection: close\r\nContent-Length: %d\r\n\r\n%s\n",
		status, http.StatusText(status), len(body)+1, body)
	c.Close()
}
