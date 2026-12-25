package identity

import "os"

// hints has nothing to add on macOS: the program file is all that is read.
func hints(int, string) (string, []string, bool) { return "", nil, true }

// Self describes this process the way a peer is described.
func Self() Peer {
	pid := os.Getpid()
	return Peer{PID: pid, UID: os.Getuid(), GID: os.Getgid(), Exe: exeOf(pid), Parents: parentsOf(pid)}
}
