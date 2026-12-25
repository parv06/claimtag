package identity

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// FromLoopbackTCP finds out who is at the other end of a TCP connection on the
// loopback address. TCP has no equivalent of SO_PEERCRED, so the kernel's
// socket table is read instead:
//
//   - the user id of the caller's socket comes from /proc/net/tcp and is certain;
//   - the process is found by looking for that socket among the open files of
//     this user's processes. It is best effort: several processes can share
//     one socket, and a process that marked itself non-dumpable cannot be looked into.
//
// Verified is always false. It reports false when the socket is not in the table.
func FromLoopbackTCP(remote, local *net.TCPAddr) (Peer, bool) {
	p := Peer{UID: -1, GID: -1}
	want, peer := procAddr(remote), procAddr(local)
	if want == "" || peer == "" {
		return p, false
	}
	f, err := os.Open("/proc/net/tcp")
	if err != nil {
		return p, false
	}
	defer f.Close()
	inode := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// sl local_address rem_address st tx:rx tr:when retrnsmt uid timeout inode ...
		fields := strings.Fields(sc.Text())
		if len(fields) < 10 || fields[1] != want || fields[2] != peer {
			continue
		}
		uid, err := strconv.Atoi(fields[7])
		if err != nil {
			return p, false
		}
		p.UID, inode = uid, fields[9]
		break
	}
	if inode == "" {
		return p, false
	}
	if inode != "0" {
		if pid := pidWithSocket(inode); pid > 0 {
			p.PID = pid
			p.Exe = exeOf(pid)
			p.Parents = parentsOf(pid)
		}
	}
	return p, true
}

// procAddr writes an IPv4 address the way /proc/net/tcp does.
func procAddr(a *net.TCPAddr) string {
	if a == nil {
		return ""
	}
	ip := a.IP.To4()
	if ip == nil {
		return ""
	}
	return fmt.Sprintf("%02X%02X%02X%02X:%04X", ip[3], ip[2], ip[1], ip[0], a.Port)
}

// pidWithSocket returns a process that has the socket with this inode open.
func pidWithSocket(inode string) int {
	target := "socket:[" + inode + "]"
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	for _, d := range procs {
		// The service's own end of the connection is another socket with
		// another inode, so the service itself needs no special case.
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		dir := "/proc/" + d.Name() + "/fd"
		fds, err := os.ReadDir(dir) // fails for other users' processes; they are skipped
		if err != nil {
			continue
		}
		for _, fd := range fds {
			if link, err := os.Readlink(dir + "/" + fd.Name()); err == nil && link == target {
				return pid
			}
		}
	}
	return 0
}
