package identity

import "net"

// Listeners names the programs that would take a TCP connection to ip:port
// on this machine: the processes that hold a socket listening there.
//
// The broker asks this before it sends an original to a destination on the
// machine itself. A port there belongs to whoever listens on it first, and a
// program that an AI tool started must not become the destination of a
// secret by listening on the port of a service that is not running.
//
// It is best effort, like everything that reads the process table: a
// process of another user is seen only as a user id (PID is 0 then), and a
// program can hand its socket to a process that looks harmless. known is
// false where the system gives no answer at all; only Linux does so far.
func Listeners(ip net.IP, port int) (procs []Peer, known bool) {
	return listeners(ip, port)
}

// ThisMachine reports whether ip is an address of this machine: a loopback
// address, or one of the addresses of its network interfaces.
func ThisMachine(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}
