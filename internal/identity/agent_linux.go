package identity

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// hints reads what the program file does not say about a process: its short
// name, and the start of its command line when that is needed. Both are
// readable for every process, whoever owns it.
//
// The command line is needed in two cases: the program file is a runtime
// such as node or python, so the tool is named by the script it runs; or the
// program file could not be read at all, as for another user's process. It
// is used for this one check and never stored: it can hold what the user
// typed.
//
// ok is false when the command line was needed and the system did not give
// it in time. See argv.
func hints(pid int, exe string) (name string, args []string, ok bool) {
	if pid <= 0 {
		return "", nil, true
	}
	name = nameOf(pid)
	if exe != "" && !isRuntime(exe) {
		return name, nil, true
	}
	args, ok = argv("/proc/" + strconv.Itoa(pid) + "/cmdline")
	return name, args, ok
}

// nameOf is the short name the kernel shows for a process, or "". It can be
// read for every process, whoever owns it. A process can change its own.
func nameOf(pid int) string {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

const (
	// argvWait is how long a command line may take. A read takes
	// microseconds; this is three orders of magnitude more.
	argvWait = 250 * time.Millisecond
	// argvReaders is how many reads may be stuck at the same time.
	argvReaders = 4
)

var (
	argvSlots = make(chan struct{}, argvReaders)
	// readArgv reads the start of a command line. Tests replace it.
	readArgv = func(path string) []byte {
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		buf := make([]byte, 4096)
		n, _ := f.Read(buf)
		return buf[:n]
	}
)

// argv gives the first two arguments of a command line, and gives up when
// the system does not answer.
//
// To read /proc/<pid>/cmdline the kernel takes a lock on that process's
// memory map, and a process can keep that lock busy: with a very large
// memory that it copies again and again, and on old kernels (before 4.17)
// with arguments that a file system of its own has to supply. The read then
// takes as long as that process likes. A program that must answer "who is
// this?" before it lets something happen cannot wait for that: so the read
// is done on the side, the caller waits a quarter of a second, and no more
// than a few reads can be stuck at once. A read that is stuck keeps its
// place until it returns, so the number of waiting threads is bounded.
func argv(path string) (args []string, ok bool) {
	select {
	case argvSlots <- struct{}{}:
	default:
		return nil, false // every reader waits on a process that does not answer
	}
	done := make(chan []byte, 1)
	go func() {
		raw := readArgv(path)
		<-argvSlots
		done <- raw
	}()
	wait := time.NewTimer(argvWait)
	defer wait.Stop()
	select {
	case raw := <-done:
		if len(raw) == 0 {
			return nil, true // a kernel thread, or a process that has ended
		}
		args = strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
		if len(args) > 2 {
			args = args[:2]
		}
		return args, true
	case <-wait.C:
		return nil, false
	}
}

// Self describes this process the way a peer is described.
func Self() Peer {
	p := Peer{PID: os.Getpid(), UID: os.Getuid(), GID: os.Getgid()}
	p.describe()
	return p
}

// ToolOf says which AI tool the process with this number is, and gives its
// program file. It looks at this one process, not at what started it. also
// names further programs that count as AI tools: the key is the name of the
// program file or the short name the system shows, in lower case.
//
// sure is false when the process could not be looked at in time. tool is
// then Unidentified, and the answer is for now only: the next look may
// succeed.
func ToolOf(pid int, also map[string]string) (tool, exe string, sure bool) {
	exe = exeOf(pid)
	name, args, ok := hints(pid, exe)
	tool, sure = toolOf(exe, name, args, ok, also)
	return tool, exe, sure
}

// toolOf decides from what was read about a process. ok says whether the
// command line could be read when it was needed.
func toolOf(exe, name string, args []string, ok bool, also map[string]string) (tool string, sure bool) {
	if tool = agentOf(exe, name, args); tool != "" {
		return tool, true
	}
	if t := also[strings.ToLower(name)]; t != "" {
		return t, true
	}
	if t := also[baseName(exe)]; t != "" {
		return t, true
	}
	if !ok {
		return Unidentified, false
	}
	return "", true
}

// ParentOf is the number of a process's parent as it is now, or 0.
func ParentOf(pid int) int { return ppidOf(pid) }
