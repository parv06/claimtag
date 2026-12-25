package daemon

import (
	"errors"
	"net"
)

// listenSocket creates the socket file. Windows has no access bits on it:
// the file is in the user's own AppData folder, which other users cannot
// open, and every caller is still checked by its user.
func listenSocket(path string, openToAll bool) (*net.UnixListener, error) {
	if openToAll {
		return nil, errors.New("a service that answers another user is supported on Linux only")
	}
	return net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
}
