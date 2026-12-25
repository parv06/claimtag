package identity

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	tcpTableOwnerPIDConnections = 4
	errInsufficientBuffer       = 122
)

// FromLoopbackTCP finds out who is at the other end of a TCP connection on
// the loopback address. Windows keeps a table of connections with the process
// that owns each; the caller's process is looked up there and its user is
// read from the process. Verified is always false.
func FromLoopbackTCP(remote, local *net.TCPAddr) (Peer, bool) {
	p := Peer{UID: -1, GID: -1}
	if remote == nil || local == nil {
		return p, false
	}
	size := uint32(16 << 10)
	for try := 0; try < 4; try++ {
		buf := make([]byte, size)
		ret, _, _ := procGetExtendedTcpTable.Call(
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
			0, windows.AF_INET, tcpTableOwnerPIDConnections, 0)
		if ret == errInsufficientBuffer {
			size += 16 << 10 // size now holds what is needed; leave room for new connections
			continue
		}
		if ret != 0 {
			return p, false
		}
		pid, ok := findTCPOwner(buf, remote, local)
		if !ok {
			return p, false
		}
		peer, err := peerOfPID(pid)
		if err != nil {
			return p, false
		}
		return peer, true
	}
	return p, false
}
