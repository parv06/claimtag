package x11

import (
	"net"
	"path/filepath"
	"testing"
)

// The user of the far end of a socket is read from the kernel: for a socket
// of this test's own, it is this user, and such a display is accepted.
func TestCheckServerOnAnOwnSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "X0")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := checkServer(c); err != nil {
		t.Errorf("a socket of this user was refused: %v", err)
	}
	// What is no local socket is not looked at here.
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	if err := checkServer(a); err != nil {
		t.Errorf("a connection that is no local socket: %v", err)
	}
}
