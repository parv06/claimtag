package identity

import (
	"errors"
	"fmt"
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// CurrentUID is the user id of this process.
func CurrentUID() int { return os.Getuid() }

// FromConn returns the kernel's view of the process that connected.
//
// The user id comes from LOCAL_PEERCRED and is certain. The process id comes
// from LOCAL_PEERPID. macOS gives no handle to the process, so Verified is
// always false: the program path and the parents are read a moment later and
// could, in principle, belong to a later process with the same number.
//
// A caller that cannot be looked at is an error, never a Peer without a
// process. LOCAL_PEERPID fails as soon as the caller has closed its end, and
// a program can send a request and hang up before the service looks. Such a
// caller would otherwise pass for one that no AI tool started, and a request
// that needs no answer (creating the vault, deleting a secret) would be
// carried out for it. The first run on a Mac showed this: the test's own
// caller, which hung up at once, came back with process 0.
func FromConn(c *net.UnixConn) (Peer, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return Peer{}, err
	}
	var (
		cred *unix.Xucred
		cerr error
		pid  int
		perr error
	)
	if err := raw.Control(func(fd uintptr) {
		cred, cerr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		pid, perr = unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
	}); err != nil {
		return Peer{}, err
	}
	if cerr != nil {
		return Peer{}, fmt.Errorf("the kernel gave no peer credentials: %w", cerr)
	}
	p := Peer{UID: int(cred.Uid), GID: -1}
	if cred.Ngroups > 0 {
		p.GID = int(cred.Groups[0])
	}
	if perr != nil || pid <= 0 {
		return p, fmt.Errorf("macOS did not say which process is calling (it closed the connection before it could be looked at): %v", perr)
	}
	p.PID = pid
	if p.Exe = exeOf(pid); p.Exe == "" {
		return p, errors.New("the calling program could not be read: it has ended, or it belongs to another user")
	}
	p.Parents = parentsOf(pid)
	return p, nil
}

// exeOf reads the path a process was started from. The kernel keeps it in
// front of the process's arguments: a 4-byte argument count, then the path.
// It fails for other users' processes, and then the path stays empty.
func exeOf(pid int) string {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return ""
	}
	exe, _ := procargs(raw)
	return exe
}

func ppidOf(pid int) int {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0
	}
	return int(kp.Eproc.Ppid)
}
