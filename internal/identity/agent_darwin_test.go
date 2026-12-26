package identity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// What macOS says about this very process: its program, its short name and
// the arguments it was started with.
func TestThisProcessAsMacOSDescribesIt(t *testing.T) {
	pid := os.Getpid()
	exe := exeOf(pid)
	if exe == "" || filepath.Base(exe) != filepath.Base(os.Args[0]) {
		t.Errorf("program %q, started as %q", exe, os.Args[0])
	}
	name, _, ok := hints(pid, exe)
	// The short name holds at most 16 characters of the file's name.
	if !ok || name == "" || !strings.HasPrefix(filepath.Base(exe), name) {
		t.Errorf("short name %q for %q (ok %v)", name, exe, ok)
	}
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		t.Fatal(err)
	}
	_, args := procargs(raw)
	if len(args) == 0 || args[0] != os.Args[0] {
		t.Errorf("arguments %q, want them to begin with %q", args, os.Args[0])
	}
	for i, a := range args {
		if i < len(os.Args) && a != os.Args[i] {
			t.Errorf("argument %d is %q, want %q", i, a, os.Args[i])
		}
	}
	// A runtime's command line is read, an ordinary program's is not.
	if _, args, _ := hints(pid, "/usr/local/bin/node"); len(args) == 0 {
		t.Error("no command line was read for a runtime")
	}
	if _, args, _ := hints(pid, "/bin/zsh"); args != nil {
		t.Errorf("a command line was read for an ordinary program: %q", args)
	}
	// The first process of the system belongs to root: nothing of it can be
	// read, and that is not a reason to distrust everything below it.
	if _, _, ok := hints(1, exeOf(1)); !ok {
		t.Error("the system's first process made the caller unidentifiable")
	}
	if got := AITool(Self()); got == Unidentified {
		t.Error("this process came out as unidentifiable")
	}
}
