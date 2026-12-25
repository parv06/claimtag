package identity

import (
	"bytes"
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
	if perr == nil && pid > 0 {
		p.PID = pid
		p.Exe = exeOf(pid)
		p.Parents = parentsOf(pid)
	}
	return p, nil
}

// exeOf reads the path a process was started from. The kernel keeps it in
// front of the process's arguments: a 4-byte argument count, then the path.
// It fails for other users' processes, and then the path stays empty.
func exeOf(pid int) string {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) <= 4 {
		return ""
	}
	raw = raw[4:]
	if i := bytes.IndexByte(raw, 0); i >= 0 {
		raw = raw[:i]
	}
	return string(raw)
}

func ppidOf(pid int) int {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0
	}
	return int(kp.Eproc.Ppid)
}
