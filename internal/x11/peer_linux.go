package x11

import (
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// checkServer refuses a display whose socket is held by another user of this
// machine. /tmp/.X11-unix is a folder that everybody may write to, and a name
// in the abstract space is free for all: where no X server holds a display
// number, any user can listen in its place, and whoever connects there hands
// that user its X authorisation and what it copies and pastes. A display
// number that is left over in a terminal from an earlier session is enough.
func checkServer(sock net.Conn) error {
	u, ok := sock.(*net.UnixConn)
	if !ok {
		return nil
	}
	raw, err := u.SyscallConn()
	if err != nil {
		return err
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return err
	}
	if credErr != nil {
		return credErr
	}
	return allowedServer(int(cred.Uid), os.Getuid())
}
