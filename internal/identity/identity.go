// Package identity finds out which program is at the other end of a socket.
//
// Everything here comes from the operating system. Nothing the caller sends
// is used. How the system is asked differs:
//
//   - Linux: SO_PEERCRED and a process handle (peer_linux.go), /proc/net/tcp (tcp_linux.go)
//   - macOS: LOCAL_PEERCRED and LOCAL_PEERPID (peer_darwin.go), lsof (tcp_darwin.go)
//   - Windows: the peer's process id of an AF_UNIX socket and that process's
//     user (peer_windows.go), the system's TCP table (tcp_windows.go)
package identity

// Proc is one process in a caller's chain of parents.
type Proc struct {
	PID int    `json:"pid"`
	Exe string `json:"exe,omitempty"`
	// Name stands in for Exe where the program file could not be read. See
	// Peer.Name.
	Name string `json:"name,omitempty"`
}

// Peer is what the kernel says about a caller.
type Peer struct {
	PID int `json:"pid"`
	// UID is the caller's user id. Windows has none: there it is the last
	// number of the user's security identifier, and -2 for a different user
	// whose identifier happens to end in the same number as the service's.
	// Compare it with CurrentUID, never with os.Getuid.
	UID int    `json:"uid"`
	GID int    `json:"gid"`
	Exe string `json:"exe,omitempty"`
	// Name is the short name the system shows for the process. It is set
	// only when the program file could not be read. That is the rule where
	// the service runs as a user of its own (the packaged install on Linux):
	// it has no right to read the program file of somebody else's process,
	// and without the name the log would hold a number and nothing else. A
	// process can give itself another short name, so Name says less than Exe.
	Name string `json:"name,omitempty"`
	// Verified is true when the kernel gave a handle to the caller's process
	// and that process was still alive after its program file was read. Then
	// PID and Exe are known to belong to the caller, and not to a later
	// process that was given the same number. Only Linux 6.5 and newer can
	// do this; it is false everywhere else.
	Verified bool `json:"verified"`
	// Parents is best effort: it is read from the system at the time of the
	// request, and a caller can detach from whoever started it.
	Parents []Proc `json:"parents,omitempty"`
}
