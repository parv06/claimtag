package identity

import (
	"os"

	"golang.org/x/sys/unix"
)

// hints reads what the program file does not say about a process: its short
// name, which macOS gives for every process, and the start of its command
// line when the program file is a runtime such as node or python, so that
// the tool is named by the script it runs. The command line can be read for
// this user's processes only. It is used for this one check and never
// stored: it can hold what the user typed.
//
// ok is always true: a program above the caller often belongs to the system,
// which shows nothing of it, and that alone must not make every caller
// unidentifiable. The caller itself is another matter: see FromConn.
func hints(pid int, exe string) (name string, args []string, ok bool) {
	if pid <= 0 {
		return "", nil, true
	}
	if kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid); err == nil {
		name = unix.ByteSliceToString(kp.Proc.P_comm[:])
	}
	if exe != "" && !isRuntime(exe) {
		return name, nil, true
	}
	if raw, err := unix.SysctlRaw("kern.procargs2", pid); err == nil {
		_, args = procargs(raw)
	}
	return name, args, true
}

// Self describes this process the way a peer is described.
func Self() Peer {
	pid := os.Getpid()
	return Peer{PID: pid, UID: os.Getuid(), GID: os.Getgid(), Exe: exeOf(pid), Parents: parentsOf(pid)}
}
