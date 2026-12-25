package identity

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// CurrentUID is the user id of this process.
func CurrentUID() int { return os.Getuid() }

// FromConn returns the kernel's view of the process that connected.
func FromConn(c *net.UnixConn) (Peer, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return Peer{}, err
	}
	var (
		cred  *unix.Ucred
		pidfd = -1
		cerr  error
	)
	if err := raw.Control(func(fd uintptr) {
		cred, cerr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if cerr != nil {
			return
		}
		// Linux 6.5 and newer. Older kernels return an error and the peer stays unverified.
		if p, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_PEERPIDFD); err == nil {
			pidfd = p
		}
	}); err != nil {
		return Peer{}, err
	}
	if cerr != nil {
		return Peer{}, fmt.Errorf("the kernel gave no peer credentials: %w", cerr)
	}
	p := Peer{PID: int(cred.Pid), UID: int(cred.Uid), GID: int(cred.Gid)}
	p.Exe = exeOf(p.PID)
	p.Parents = parentsOf(p.PID)
	if pidfd >= 0 {
		// Signal 0 only asks whether the process behind the handle still exists.
		// If it does, its number was not reused while /proc was read above.
		if unix.PidfdSendSignal(pidfd, 0, nil, 0) == nil {
			p.Verified = true
		} else {
			p.Exe, p.Parents = "", nil
		}
		unix.Close(pidfd)
	}
	return p, nil
}

func exeOf(pid int) string {
	exe, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return ""
	}
	return exe
}

// ppidOf reads the parent's number from /proc/<pid>/stat. The second field is
// the program's name in brackets and may itself contain brackets and spaces,
// so the line is split after the last ')'.
func ppidOf(pid int) int {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	s := string(raw)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 2 {
		return 0
	}
	ppid, _ := strconv.Atoi(f[1])
	return ppid
}
