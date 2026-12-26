package identity

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// procAddr6 writes an IPv6 address the way /proc/net/tcp6 does: four words
// of 32 bits, each printed as the machine holds it.
func procAddr6(ip net.IP, port int) string {
	ip = ip.To16()
	if ip == nil {
		return ""
	}
	var b strings.Builder
	for i := 0; i < 16; i += 4 {
		fmt.Fprintf(&b, "%08X", binary.NativeEndian.Uint32(ip[i:i+4]))
	}
	return fmt.Sprintf("%s:%04X", b.String(), port)
}

// listenRows returns the user id and the inode of every listening socket in
// a table of /proc/net whose local address is one of want.
func listenRows(table string, want map[string]bool) (rows [][2]string, ok bool) {
	f, err := os.Open(table)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// sl local_address rem_address st tx:rx tr:when retrnsmt uid timeout inode ...
		fields := strings.Fields(sc.Text())
		if len(fields) < 10 || fields[3] != "0A" || !want[fields[1]] {
			continue
		}
		rows = append(rows, [2]string{fields[7], fields[9]})
	}
	return rows, true
}

func listeners(ip net.IP, port int) ([]Peer, bool) {
	if port <= 0 || port > 65535 {
		return nil, false
	}
	// A connection to ip:port is taken by a socket bound to that address or
	// to every address. A socket of the IPv6 kind bound to every address
	// takes IPv4 connections too, unless it was told not to; that cannot
	// be read here, so such a socket counts.
	want4, want6 := map[string]bool{}, map[string]bool{}
	if v4 := ip.To4(); v4 != nil {
		want4[procAddr(&net.TCPAddr{IP: v4, Port: port})] = true
		want4[procAddr(&net.TCPAddr{IP: net.IPv4zero, Port: port})] = true
		want6[procAddr6(v4, port)] = true // ::ffff:a.b.c.d
	} else {
		want6[procAddr6(ip, port)] = true
	}
	want6[procAddr6(net.IPv6zero, port)] = true
	rows, ok := listenRows("/proc/net/tcp", want4)
	rows6, ok6 := listenRows("/proc/net/tcp6", want6)
	if !ok && !ok6 {
		return nil, false
	}
	uidOf := map[string]int{} // by inode
	var out []Peer
	for _, r := range append(rows, rows6...) {
		uid, err := strconv.Atoi(r[0])
		if err != nil {
			continue
		}
		if r[1] == "0" {
			out = append(out, Peer{UID: uid, GID: -1})
			continue
		}
		uidOf[r[1]] = uid
	}
	if len(uidOf) == 0 {
		return out, true
	}
	held := map[string]bool{}
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return out, true
	}
	for _, d := range procs {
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
			link, err := os.Readlink(dir + "/" + fd.Name())
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")
			if uid, ok := uidOf[inode]; ok {
				held[inode] = true
				out = append(out, Peer{PID: pid, UID: uid, GID: -1, Exe: exeOf(pid), Parents: parentsOf(pid)})
				break // one entry for a process, however many copies of the socket it holds
			}
		}
	}
	// A socket nobody could be found for: its user is still known.
	for inode, uid := range uidOf {
		if !held[inode] {
			out = append(out, Peer{UID: uid, GID: -1})
		}
	}
	return out, true
}
