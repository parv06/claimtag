package identity

import "net"

// findTCPOwner reads the table Windows returns for
// GetExtendedTcpTable(TCP_TABLE_OWNER_PID_CONNECTIONS) and returns the process
// that owns the connection from one address to the other.
//
// The table is a 4-byte row count followed by rows of six 4-byte fields:
// state, local address, local port, remote address, remote port, process id.
// Addresses and ports are in network byte order; a port uses the first two
// bytes of its field.
func findTCPOwner(table []byte, from, to *net.TCPAddr) (pid uint32, ok bool) {
	fromIP, toIP := from.IP.To4(), to.IP.To4()
	if fromIP == nil || toIP == nil || len(table) < 4 {
		return 0, false
	}
	le := func(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24 }
	port := func(b []byte) int { return int(b[0])<<8 | int(b[1]) }
	const rowSize = 24
	n := int(le(table))
	for i := 0; i < n; i++ {
		off := 4 + i*rowSize
		if off+rowSize > len(table) {
			break
		}
		row := table[off : off+rowSize]
		if net.IP(row[4:8]).Equal(fromIP) && port(row[8:10]) == from.Port &&
			net.IP(row[12:16]).Equal(toIP) && port(row[16:18]) == to.Port {
			return le(row[20:24]), true
		}
	}
	return 0, false
}
