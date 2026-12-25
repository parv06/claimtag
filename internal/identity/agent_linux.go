package identity

import (
	"os"
	"strconv"
	"strings"
)

// hints reads a process's short name and the start of its command line. Both
// are readable for every process, whoever owns it. The command line is used
// for this one check and is never stored: it can hold what the user typed.
func hints(pid int) (name string, argv []string) {
	if pid <= 0 {
		return "", nil
	}
	dir := "/proc/" + strconv.Itoa(pid)
	if raw, err := os.ReadFile(dir + "/comm"); err == nil {
		name = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile(dir + "/cmdline"); err == nil {
		if len(raw) > 4096 {
			raw = raw[:4096]
		}
		argv = strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
		if len(argv) > 2 {
			argv = argv[:2]
		}
	}
	return name, argv
}

// Self describes this process the way a peer is described.
func Self() Peer {
	pid := os.Getpid()
	return Peer{PID: pid, UID: os.Getuid(), GID: os.Getgid(), Exe: exeOf(pid), Parents: parentsOf(pid)}
}
