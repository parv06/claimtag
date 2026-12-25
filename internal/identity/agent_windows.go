package identity

import "os"

// hints has nothing to add on Windows: the program file is all that is read.
func hints(int, string) (string, []string, bool) { return "", nil, true }

// Self describes this process the way a peer is described.
func Self() Peer {
	pid := uint32(os.Getpid())
	return Peer{PID: int(pid), UID: CurrentUID(), GID: -1, Exe: exeOf(pid), Parents: parentsOf(pid)}
}
