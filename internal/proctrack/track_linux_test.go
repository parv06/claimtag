package proctrack

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// message builds one process event the way the kernel sends it.
func message(what uint32, nums ...int32) []byte {
	le := binary.NativeEndian
	b := make([]byte, nlHeader+cnHeader+evHeader+4*len(nums))
	le.PutUint32(b[0:], uint32(len(b)))
	le.PutUint32(b[nlHeader+0:], cnIdxProc)
	le.PutUint32(b[nlHeader+4:], cnValProc)
	le.PutUint32(b[nlHeader+12:], 77)
	le.PutUint32(b[nlHeader+cnHeader:], what)
	for i, n := range nums {
		le.PutUint32(b[nlHeader+cnHeader+evHeader+4*i:], uint32(n))
	}
	return b
}

func TestParse(t *testing.T) {
	var b []byte
	b = append(b, message(evFork, 10, 11, 20, 21)...)
	b = append(b, message(evExec, 30, 31)...)
	b = append(b, message(evExit, 40, 41, 0, 17)...)
	b = append(b, message(0x200, 50, 51)...) // a name change: carried, not understood
	got := parse(b)
	want := []event{
		{what: evFork, a: 10, b: 11, c: 20, d: 21, ack: 77},
		{what: evExec, a: 30, b: 31, ack: 77},
		{what: evExit, a: 40, b: 41, ack: 77},
		{what: 0x200, ack: 77},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	// Cut short, another sender's kind, a length that lies: nothing, and no panic.
	for i := 0; i < len(b); i += 7 {
		parse(b[:i])
	}
	other := message(evFork, 1, 2, 3, 4)
	binary.NativeEndian.PutUint32(other[nlHeader:], 9)
	if got := parse(other); len(got) != 0 {
		t.Errorf("a message of another kind was read as %+v", got)
	}
	lies := message(evFork, 1, 2, 3, 4)
	binary.NativeEndian.PutUint32(lies, 1<<30)
	if got := parse(lies); len(got) != 0 {
		t.Errorf("a message with a wrong length was read as %+v", got)
	}
}

// A process that cannot be looked at counts as a tool for the question at
// hand, and for that question only: nothing is remembered, so that a process
// which was merely slow to answer is not held to it.
// The process numbers in the tests that follow are above the largest that
// Linux gives out (4194304): no process of this machine has them.
func TestUnsure(t *testing.T) {
	const shell, hidden, child = 5000001, 5000002, 5000003
	unreadable := true
	tr := &Tracker{procs: map[int]*proc{}, logf: t.Logf, c: &conn{fd: -1}, swept: time.Now(),
		classify: func(pid int) (string, string, bool) {
			if pid == hidden && unreadable {
				return "cannot be looked at", "", false
			}
			return "", "", true
		}}
	tr.procs[shell] = &proc{checked: true}
	tr.apply(event{what: evFork, a: shell, b: shell, c: hidden, d: hidden})
	tr.apply(event{what: evExec, a: hidden, b: hidden})
	if p := tr.procs[hidden]; p.tool != nil || p.checked {
		t.Fatalf("after running a program that could not be looked at: %+v", p)
	}
	if got := tr.find(hidden); got == nil || got.Name != "cannot be looked at" || got.PID != hidden {
		t.Fatalf("a process that cannot be looked at: %+v", got)
	}
	if p := tr.procs[hidden]; p.tool != nil || p.checked {
		t.Errorf("the answer for the moment was remembered: %+v", p)
	}
	// What it starts is asked about through it, as long as it is there.
	tr.apply(event{what: evFork, a: hidden, b: hidden, c: child, d: child})
	if tr.procs[child].tool != nil {
		t.Error("the child was linked for good")
	}
	// It answers again: an ordinary program after all.
	unreadable = false
	if got := tr.find(hidden); got != nil {
		t.Errorf("once it could be looked at: %+v", got)
	}
	if !tr.procs[hidden].checked {
		t.Error("a look that succeeded was not remembered")
	}
}

func TestApply(t *testing.T) {
	isTool := map[int]bool{}
	tr := &Tracker{procs: map[int]*proc{}, logf: t.Logf, c: &conn{fd: -1}, swept: time.Now(),
		classify: func(pid int) (string, string, bool) {
			if isTool[pid] {
				return "Test Tool", "/x/tool", true
			}
			return "", "", true
		}}
	const (
		shell, tool, child, thread, grand, other, late = 5000001, 5000002, 5000003, 5000004, 5000005, 5000006, 5000007
	)
	const tool2 = 5000008
	tr.procs[shell] = &proc{checked: true}
	tr.procs[tool2] = &proc{checked: true, tool: &Tool{Name: "Test Tool", PID: tool2}}
	tr.apply(event{what: evFork, a: shell, b: shell, c: tool, d: tool})
	if tr.procs[tool].tool != nil {
		t.Fatal("a shell's child is linked to a tool before it ran one")
	}
	isTool[tool] = true
	tr.apply(event{what: evExec, a: tool, b: tool})
	if tr.procs[tool].tool == nil {
		t.Fatal("running the tool's program did not mark the process")
	}
	tr.apply(event{what: evFork, a: tool, b: tool, c: child, d: child})
	tr.apply(event{what: evFork, a: tool, b: tool, c: thread, d: tool}) // a thread of the tool
	if tr.procs[thread] != nil {
		t.Error("a new thread was taken for a new process")
	}
	// The child runs another program, starts a child of its own from one
	// of its threads, and both parents end.
	isTool[child] = false
	tr.apply(event{what: evExec, a: child, b: child})
	tr.apply(event{what: evFork, a: child + 500, b: child, c: grand, d: grand})
	tr.apply(event{what: evExit, a: tool, b: tool})
	tr.apply(event{what: evExit, a: child, b: child})
	if tr.procs[tool] == nil || tr.procs[child] == nil || len(tr.dead) != 2 {
		t.Fatalf("processes that ended must stay until the reading is through: %d ended, %v %v", len(tr.dead), tr.procs[tool], tr.procs[child])
	}
	// An event that was waiting names the child as the parent although the
	// child is gone by now: the link must still be handed down.
	tr.apply(event{what: evFork, a: child, b: child, c: late, d: late})
	if got := tr.procs[late]; got == nil || got.tool == nil || got.tool.PID != tool {
		t.Errorf("a process whose start was read after its parent's end lost the link: %+v", got)
	}
	tr.bury()
	if tr.procs[tool] != nil || tr.procs[child] != nil || len(tr.dead) != 0 {
		t.Error("processes that ended are still in the table after the reading")
	}
	if got := tr.procs[grand]; got == nil || got.tool == nil || got.tool.PID != tool || got.tool.Name != "Test Tool" {
		t.Errorf("the grandchild lost its link when its parents ended: %+v", got)
	}
	// The number of a process that ended is given to an unrelated one.
	tr.apply(event{what: evFork, a: shell, b: shell, c: child, d: child})
	if tr.procs[child].tool != nil {
		t.Error("a new process inherited the link of the old process with the same number")
	}
	// The same while the old process still waits to be taken out: the new
	// one has an entry of its own, and that one stays.
	tr.apply(event{what: evFork, a: tool2, b: tool2, c: grand, d: grand})
	old := tr.procs[grand]
	tr.apply(event{what: evExit, a: grand, b: grand})
	tr.apply(event{what: evFork, a: shell, b: shell, c: grand, d: grand})
	tr.bury()
	if now := tr.procs[grand]; now == nil || now == old || now.tool != nil {
		t.Errorf("a new process with the number of one that waits to be taken out: %+v", now)
	}
	tr.apply(event{what: evFork, a: shell, b: shell, c: other, d: other})
	if tr.procs[other].tool != nil {
		t.Error("a shell's other child is linked to the tool")
	}
}

// world starts real processes: a copy of the shell under a name that the
// test's Classify takes for an AI tool, and what that copy starts.
//
// (TestUnsure, below, needs no processes.)
type world struct {
	t    *testing.T
	dir  string
	tool string
	pids []int
	look func(pid int) // called for a starter before it is let go
}

func newWorld(t *testing.T) *world {
	t.Helper()
	sh, err := filepath.EvalSymlinks("/bin/sh")
	if err != nil {
		t.Skip("no /bin/sh")
	}
	w := &world{t: t, dir: t.TempDir()}
	w.tool = filepath.Join(w.dir, "fake-ai-tool")
	raw, err := os.ReadFile(sh)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.tool, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, pid := range w.pids {
			// Only what this test started: each of them is a sleep.
			if exe, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe"); filepath.Base(exe) == "sleep" {
				syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	return w
}

func (w *world) classify(pid int) (string, string, bool) {
	exe, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if exe == w.tool {
		return "Test Tool", exe, true
	}
	return "", exe, true
}

// run starts program -c script and returns the number that the script
// wrote into the file it was given as $1.
func (w *world) run(program, script string, wait bool) (cmd *exec.Cmd, pid int) {
	w.t.Helper()
	file := filepath.Join(w.dir, fmt.Sprintf("pid%d", len(w.pids)))
	cmd = exec.Command(program, "-c", script, "sh", file)
	if err := cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	if !wait {
		w.t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if raw, err := os.ReadFile(file); err == nil && strings.HasSuffix(string(raw), "\n") {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
			w.pids = append(w.pids, pid)
			if wait {
				// The starter is still there: let whoever follows the
				// processes see it, then let it end.
				if w.look != nil {
					w.look(cmd.Process.Pid)
				}
				os.WriteFile(file+".go", nil, 0o600)
				cmd.Wait()
			}
			return cmd, pid
		}
	}
	w.t.Fatalf("%s wrote no process number", script)
	return nil, 0
}

const (
	// A child that stays the tool's child.
	stays = `sleep 60 & echo $! > "$1"; wait`
	// A child that detaches: a new session, and the starter ends as soon
	// as the test lets it (see run). A program is recognised as a tool
	// when the event about its start is read, so a stand-in that ended
	// within a millisecond would be missed whenever the reading is late; a
	// tool that a person uses runs far longer.
	detaches = `setsid sh -c 'echo $$ > "$1"; exec sleep 60' sh "$1" > /dev/null 2>&1 & while [ ! -e "$1.go" ]; do sleep 0.01; done`
)

func TestFollowsWhatAToolStarted(t *testing.T) {
	w := newWorld(t)
	var said []string
	tr := New(w.classify, func(f string, a ...any) { said = append(said, fmt.Sprintf(f, a...)) })
	defer tr.Close()
	if !tr.Events() {
		t.Skipf("no process events here: %v", said)
	}

	w.look = func(pid int) { tr.Of(pid) }
	_, child := w.run(w.tool, stays, false)
	if tool := tr.Of(child); tool == nil || tool.Name != "Test Tool" || tool.Exe != w.tool {
		t.Errorf("a child of the tool: %+v", tool)
	}

	_, plain := w.run("/bin/sh", stays, false)
	if tool := tr.Of(plain); tool != nil {
		t.Errorf("a child of an ordinary shell is linked to %+v", tool)
	}

	starter, detached := w.run(w.tool, detaches, true)
	if parent, _, _, _ := stat(detached); parent == starter.Process.Pid {
		t.Fatalf("the detached process still has the tool as its parent")
	}
	tool := tr.Of(detached)
	if tool == nil || tool.Name != "Test Tool" || tool.PID != starter.Process.Pid {
		t.Errorf("a detached child of the tool, whose starter has ended: %+v (the starter was %d)", tool, starter.Process.Pid)
	}

	_, plainDetached := w.run("/bin/sh", detaches, true)
	if tool := tr.Of(plainDetached); tool != nil {
		t.Errorf("a detached child of an ordinary shell is linked to %+v", tool)
	}

	// The whole process table is read again, as after dropped events: the
	// detached child is still the same process and keeps its link.
	tr.mu.Lock()
	tr.scan()
	tr.mu.Unlock()
	if tool := tr.Of(detached); tool == nil || tool.PID != starter.Process.Pid {
		t.Errorf("after the table was read again the detached child is linked to %+v", tool)
	}
	if tool := tr.Of(plainDetached); tool != nil {
		t.Errorf("after the table was read again an ordinary process is linked to %+v", tool)
	}

	// When it ends it leaves the table.
	syscall.Kill(detached, syscall.SIGKILL)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		tr.Of(os.Getpid())
		tr.mu.Lock()
		_, still := tr.procs[detached]
		tr.mu.Unlock()
		if !still {
			break
		}
		if time.Now().After(end) {
			t.Errorf("a process that ended is still in the table")
			break
		}
	}
}

func TestAShellThatBecomesTheTool(t *testing.T) {
	w := newWorld(t)
	tr := New(w.classify, t.Logf)
	defer tr.Close()
	if !tr.Events() {
		t.Skip("no process events here")
	}
	file := filepath.Join(w.dir, "late")
	cmd := exec.Command("/bin/sh", "-c", `exec "$1" -c 'sleep 60 & echo $! > "$1"; wait' sh "$2"`, "sh", w.tool, file)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	var pid int
	for end := time.Now().Add(5 * time.Second); pid == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if raw, err := os.ReadFile(file); err == nil && strings.HasSuffix(string(raw), "\n") {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		}
	}
	if pid == 0 {
		t.Fatal("no process number was written")
	}
	w.pids = append(w.pids, pid)
	if tool := tr.Of(pid); tool == nil || tool.PID != cmd.Process.Pid {
		t.Errorf("the child of a shell that became the tool: %+v", tool)
	}
}

// Without process events only the living parents can be looked at. This is
// the limit that the events are there to lift.
func TestWithoutEvents(t *testing.T) {
	w := newWorld(t)
	tr := start(nil, w.classify, t.Logf)
	defer tr.Close()
	_, child := w.run(w.tool, stays, false)
	if tool := tr.Of(child); tool == nil || tool.Name != "Test Tool" {
		t.Errorf("a child of the tool: %+v", tool)
	}
	_, detached := w.run(w.tool, detaches, true)
	if tool := tr.Of(detached); tool != nil {
		t.Errorf("without events a detached child cannot be linked, yet: %+v", tool)
	}
	if len(tr.procs) != 0 {
		t.Errorf("without events nothing may be remembered, yet %d entries are", len(tr.procs))
	}
}
