package identity

import (
	"context"
	"net"
	"os/exec"
	"strconv"
	"time"
)

// lsofPath is the copy of lsof that ships with macOS.
const lsofPath = "/usr/sbin/lsof"

// FromLoopbackTCP finds out who is at the other end of a TCP connection on
// the loopback address.
//
// macOS has no table of sockets a program can read without special rights,
// so the system's own lsof is asked. Without admin rights lsof lists only
// the processes of the user who runs it, which is the service's user: a
// caller of another user is not found and is refused as unidentified.
// Verified is always false. One lookup is made per connection.
func FromLoopbackTCP(remote, local *net.TCPAddr) (Peer, bool) {
	p := Peer{UID: -1, GID: -1}
	if remote == nil || local == nil || remote.IP.To4() == nil || local.IP.To4() == nil {
		return p, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	from := remote.IP.To4().String() + ":" + strconv.Itoa(remote.Port)
	to := local.IP.To4().String() + ":" + strconv.Itoa(local.Port)
	// The command and its arguments are fixed; nothing a caller sends is in them
	// except its own port number, as digits.
	out, _ := exec.CommandContext(ctx, lsofPath, "-nP", "-a", "-iTCP@"+from, "-sTCP:ESTABLISHED", "-Fpun").Output()
	pid, uid, ok := parseLsof(string(out), from, to)
	if !ok {
		return p, false
	}
	p.PID, p.UID = pid, uid
	p.Exe = exeOf(pid)
	p.Parents = parentsOf(pid)
	return p, true
}
