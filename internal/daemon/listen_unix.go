//go:build unix

package daemon

import (
	"net"

	"golang.org/x/sys/unix"
)

// listenSocket creates the socket file with its access rights already set:
// for the service's user only, or for everyone when the service answers
// another user.
func listenSocket(path string, openToAll bool) (*net.UnixListener, error) {
	mask := 0o177
	if openToAll {
		mask = 0o111
	}
	old := unix.Umask(mask)
	defer unix.Umask(old)
	return net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
}
