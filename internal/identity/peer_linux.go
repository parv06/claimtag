package identity

import (
	"errors"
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
//
// A caller that cannot be looked at is an error, never a Peer without a
// program and without parents: such a one would pass for a program that no
// AI tool started. A program can send a request and end before the service
// looks, and a request that needs no answer would then be carried out for it.
//
// Where the kernel gives a handle to the caller's process (Linux 6.5 and
// newer), the handle is asked after /proc was read whether the process has
// ended. It has not: so its number was not given to another process in the
// meantime, what was read is about the caller, and Verified is true. The
// question needs no right over the process, which matters when the service
// runs as a user of its own and every caller belongs to somebody else.
func FromConn(c *net.UnixConn) (Peer, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return Peer{}, err
	}
	var (
		cred  *unix.Ucred
		pidfd = -1
		cerr  error
		herr  error
	)
	if err := raw.Control(func(fd uintptr) {
		cred, cerr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if cerr != nil {
			return
		}
		if pidfd, herr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_PEERPIDFD); herr != nil {
			pidfd = -1
		}
	}); err != nil {
		return Peer{}, err
	}
	if cerr != nil {
		return Peer{}, fmt.Errorf("the kernel gave no peer credentials: %w", cerr)
	}
	if pidfd >= 0 {
		defer unix.Close(pidfd)
	}
	p := Peer{PID: int(cred.Pid), UID: int(cred.Uid), GID: int(cred.Gid)}
	switch {
	case p.PID <= 0:
		return p, errors.New("the calling process cannot be seen from here: it runs in another process namespace")
	case errors.Is(herr, unix.EINVAL), errors.Is(herr, unix.ESRCH):
		// Kernels that know the option answer so for a process that is gone.
		// Older ones do not know it (ENOPROTOOPT) and the caller stays unverified.
		return p, errEnded
	}
	p.describe()
	if _, err := os.Stat("/proc/" + strconv.Itoa(p.PID) + "/stat"); err != nil {
		p.forget()
		// Not there: the process has ended, or /proc hides it. The handle
		// tells the two apart; without one, "ended" is the likelier.
		if os.IsNotExist(err) && (pidfd < 0 || ended(pidfd)) {
			return p, errEnded
		}
		return p, fmt.Errorf("the calling process %d runs, but this service cannot see it in /proc (%v). When /proc hides other users' processes (the mount option hidepid), the service's user needs the right to see them", p.PID, err)
	}
	if pidfd >= 0 {
		if ended(pidfd) {
			p.forget()
			return p, errEnded
		}
		p.Verified = true
	}
	return p, nil
}

var errEnded = errors.New("the calling program ended before it could be looked at")

// ended asks a handle whether its process has ended: the handle becomes
// readable when it does. When the question cannot be put, the answer is yes.
func ended(pidfd int) bool {
	fds := []unix.PollFd{{Fd: int32(pidfd), Events: unix.POLLIN}}
	for {
		n, err := unix.Poll(fds, 0)
		if err == unix.EINTR {
			continue
		}
		return err != nil || n > 0
	}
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
