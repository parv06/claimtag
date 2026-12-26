package identity

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// A process is described by its program file or, where that cannot be read,
// by its short name: by one of them, and never by both.
func TestProgramOrName(t *testing.T) {
	self := Self()
	if self.Exe == "" || self.Name != "" {
		t.Errorf("this process: program file %q, name %q; want the file alone", self.Exe, self.Name)
	}
	for _, pr := range self.Parents {
		if (pr.Exe == "") == (pr.Name == "") {
			// A parent can end between the two reads; it is then gone.
			if _, err := os.Stat("/proc/" + strconv.Itoa(pr.PID)); err == nil {
				t.Errorf("parent %d: program file %q, name %q; want exactly one of them", pr.PID, pr.Exe, pr.Name)
			}
		}
	}
}

// The first process of the system belongs to root. Without root's rights its
// program file cannot be read, as no program file of the owner's processes
// can be read by the packaged service; its short name can.
func TestNameOfAProcessWhoseProgramFileCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every program file")
	}
	if exeOf(1) != "" {
		t.Skip("the first process's program file can be read here")
	}
	raw, err := os.ReadFile("/proc/1/comm")
	if err != nil {
		t.Skip("the first process is not shown here:", err)
	}
	exe, name := programOf(1)
	if exe != "" || name == "" || name != strings.TrimSpace(string(raw)) {
		t.Errorf("programOf(1) = %q, %q; the system names it %q", exe, name, strings.TrimSpace(string(raw)))
	}
	// The same is said of it as a parent.
	chain := parentsOf(os.Getpid())
	if len(chain) == 0 {
		t.Fatal("this process has no parents")
	}
	if last := chain[len(chain)-1]; last.PID == 1 && (last.Exe != "" || last.Name != name) {
		t.Errorf("as a parent: %+v, want the name %q", last, name)
	}
}
