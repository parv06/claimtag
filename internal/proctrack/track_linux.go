// Package proctrack answers one question about a process: was it started by
// an AI tool, however long ago and through however many other programs?
//
// Looking at a process's parents is not enough. A program that detaches (it
// starts a child and ends, as nohup, setsid and a shell's "&" make it do) is
// handed to the first process of the system, and the link to the tool is
// gone. So this package also listens to the kernel's process events and
// hands the tool's name down at each start of a process. A child keeps it
// whatever becomes of its parent.
//
// What it cannot follow, by design of the operating system:
//
//   - a program that some other program starts on the tool's request: a
//     systemd unit, a cron or at job, a container, a command typed into
//     another terminal, a line left in a shell's start-up file;
//   - a child made with the rarely used clone flag CLONE_PARENT by a process
//     that has already detached: the kernel reports it as the child of the
//     process that adopted its maker;
//   - a process that detached before this package began to listen, or in a
//     moment when the kernel had to drop events (that is logged);
//   - what a tool left behind when the tool itself ran for a few thousandths
//     of a second only: a program is recognised as a tool by looking at it
//     when the event about its start is read, and by then it must still be
//     there. A tool that a person uses runs far longer.
//
// One rule keeps a link from being lost: an entry is never taken out of the
// table because of what the system shows now. Events are read later than
// they happen, and a process that is gone now may still be named as the
// parent in an event that waits to be read. So a process that has ended is
// only marked as ended, and taken out once every event that was waiting at
// that moment has been read.
package proctrack

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Tool is the AI tool that a process was started by.
type Tool struct {
	Name string // which tool, for example "Claude Code"
	PID  int    // the process that was recognised as the tool
	Exe  string // its program file
}

type proc struct {
	parent  int
	tool    *Tool
	checked bool   // its own program was looked at since it last ran one
	born    uint64 // when it started; read only for a process linked to a tool
	over    bool   // it has ended and waits to be taken out
}

// A grave is an entry of a process that has ended.
type grave struct {
	pid int
	p   *proc
}

// Classify says which AI tool a process is by its own program, or "", and
// gives its program file. It is called often and must not block.
//
// sure is false when the process could not be looked at just now. tool then
// names that state, the process counts as a tool for this one question, and
// nothing is remembered: the next question looks again.
type Classify func(pid int) (tool, exe string, sure bool)

// Tracker follows which processes descend from an AI tool.
type Tracker struct {
	mu       sync.Mutex
	c        *conn // nil: no process events; only the living parents are looked at
	procs    map[int]*proc
	classify Classify
	logf     func(string, ...any)
	swept    time.Time
	dead     []grave // ended, seen so while events may still have been waiting
	lost     int
	done     chan struct{}
	wg       sync.WaitGroup
}

// New starts a tracker. Where the kernel gives no process events it still
// works, by looking at a process's living parents, and says so once through
// logf.
func New(classify Classify, logf func(string, ...any)) *Tracker {
	c, err := dial()
	if err != nil {
		logf("process events are not available (%v): a program that detached from the AI tool that started it will not be recognised", err)
		c = nil
	}
	return start(c, classify, logf)
}

func start(c *conn, classify Classify, logf func(string, ...any)) *Tracker {
	t := &Tracker{c: c, procs: map[int]*proc{}, classify: classify, logf: logf, done: make(chan struct{}), swept: time.Now()}
	if c == nil {
		return t
	}
	// The socket is open already, so what starts during the first look at
	// the process table waits there and is applied after it.
	t.mu.Lock()
	t.scan()
	t.drain()
	t.mu.Unlock()
	t.wg.Add(1)
	go t.loop()
	return t
}

// Events says whether the kernel's process events are being followed.
func (t *Tracker) Events() bool { return t.c != nil }

// Lost is how many times the kernel dropped process events so far.
func (t *Tracker) Lost() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.lost
}

// Of says which AI tool the process was started by, or nil.
//
// Call it while the process cannot run on, as it is while it waits for a
// file-open answer: every event about it is then already on the socket, and
// is applied here before the answer is given.
func (t *Tracker) Of(pid int) *Tool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.c != nil {
		t.drain()
	}
	return t.find(pid)
}

// Close stops listening.
func (t *Tracker) Close() {
	close(t.done)
	t.wg.Wait()
	if t.c != nil {
		t.c.close()
	}
}

// loop keeps the socket empty while nobody asks, so that it does not fill.
func (t *Tracker) loop() {
	defer t.wg.Done()
	for {
		select {
		case <-t.done:
			return
		default:
		}
		unix.Poll([]unix.PollFd{{Fd: int32(t.c.fd), Events: unix.POLLIN}}, 250)
		t.mu.Lock()
		t.drain()
		t.mu.Unlock()
	}
}

// drain applies every event that waits on the socket, in order.
func (t *Tracker) drain() {
	for {
		evs, err := t.c.read()
		switch err {
		case nil:
			for _, ev := range evs {
				t.apply(ev)
			}
			continue
		case unix.ENOBUFS:
			t.lost++
			t.logf("the kernel dropped process events (%d time(s) so far): the process table is read again, and a program that detached in that moment is no longer linked to its AI tool", t.lost)
			t.scan()
			continue
		case unix.EINTR:
			continue
		}
		break // EAGAIN: nothing more
	}
	t.bury()
	// Now and then, look for entries whose end went unnoticed: the event
	// about an end can be read a moment before the system shows the process
	// as ended. They go the same way, at the end of the next reading.
	if time.Since(t.swept) > 30*time.Second {
		t.swept = time.Now()
		for pid, p := range t.procs {
			if !p.over && gone(pid) {
				p.over = true
				t.dead = append(t.dead, grave{pid, p})
			}
		}
	}
}

// bury takes out the entries of processes that have ended. It is called
// when everything that waited has been read: a process that was seen to
// have ended before that can be named by no event any more. If its number
// was given to a new process meanwhile, that one has an entry of its own,
// which stays.
func (t *Tracker) bury() {
	for _, g := range t.dead {
		if t.procs[g.pid] == g.p {
			delete(t.procs, g.pid)
		}
	}
	t.dead = t.dead[:0]
}

func (t *Tracker) apply(ev event) {
	switch ev.what {
	case evFork:
		parent, child := ev.b, ev.d
		if ev.c != ev.d {
			return // a new thread of a known process
		}
		// The child runs its parent's program and has its parent's link.
		// What the table said about this number before was about an older
		// process.
		p := &proc{parent: parent}
		if up := t.procs[parent]; up != nil {
			p.tool, p.checked = up.tool, up.checked
		} else {
			p.tool = t.find(parent)
		}
		if p.tool != nil {
			p.born = born(child)
		}
		t.procs[child] = p
	case evExec:
		pid := ev.b
		p := t.entry(pid)
		name, exe, sure := t.classify(pid)
		p.checked = sure // not looked at: looked at again when it is asked about
		if sure && name != "" && p.tool == nil {
			p.tool, p.born = &Tool{Name: name, PID: pid, Exe: exe}, born(pid)
		}
		// A link is never taken away: a tool's child that runs another
		// program is still the tool's child.
	case evExit:
		// One event comes for each thread, in any order. The process is
		// over when none is left. Its entry stays until the reading is
		// through: an event further on may name it as the parent.
		if p := t.procs[ev.b]; p != nil && !p.over && gone(ev.b) {
			p.over = true
			t.dead = append(t.dead, grave{ev.b, p})
		}
	}
}

func (t *Tracker) entry(pid int) *proc {
	p := t.procs[pid]
	if p == nil {
		parent, _, _, _ := stat(pid)
		p = &proc{parent: parent}
		t.procs[pid] = p
	}
	return p
}

// find looks at the process and then at its living parents, one after the
// other, until one of them is an AI tool or is linked to one.
func (t *Tracker) find(pid int) *Tool {
	var tool *Tool
	var passed []int
	for cur, steps := pid, 0; cur > 0 && steps < 64; steps++ {
		p := t.procs[cur]
		if p != nil && p.tool != nil {
			tool = p.tool
			break
		}
		if p == nil || !p.checked {
			name, exe, sure := t.classify(cur)
			if !sure {
				// For this question only, and nothing is remembered.
				return &Tool{Name: name, PID: cur, Exe: exe}
			}
			if name != "" {
				tool = &Tool{Name: name, PID: cur, Exe: exe}
				passed = append(passed, cur)
				break
			}
			if p != nil {
				p.checked = true
			}
		}
		passed = append(passed, cur)
		next, _, _, ok := stat(cur)
		if !ok || next == cur {
			break
		}
		cur = next
	}
	// Remember it, so that the link holds when the parents are gone. That
	// is only safe with events: without them nothing would take an entry
	// away when its process ends.
	if tool != nil && t.c != nil {
		for _, q := range passed {
			p := t.entry(q)
			if p.tool == nil {
				p.tool, p.born = tool, born(q)
			}
		}
	}
	return tool
}

// scan reads the whole process table. A link that is already known is kept
// for a process that is still the same one.
func (t *Tracker) scan() {
	names, err := os.ReadDir("/proc")
	if err != nil {
		t.logf("the process table cannot be read: %v", err)
		return
	}
	old, fresh := t.procs, map[int]*proc{}
	t.dead = t.dead[:0] // they belong to the old table
	for _, n := range names {
		pid, err := strconv.Atoi(n.Name())
		if err != nil {
			continue
		}
		parent, started, _, ok := stat(pid)
		if !ok {
			continue
		}
		name, exe, sure := t.classify(pid)
		p := &proc{parent: parent, checked: sure, born: started}
		if sure && name != "" {
			p.tool = &Tool{Name: name, PID: pid, Exe: exe}
		} else if was := old[pid]; was != nil && was.tool != nil && was.born == started && started != 0 {
			p.tool = was.tool
		}
		fresh[pid] = p
	}
	for _, p := range fresh {
		for up, steps := fresh[p.parent], 0; p.tool == nil && up != nil && steps < 64; steps++ {
			p.tool, up = up.tool, fresh[up.parent]
		}
	}
	t.procs = fresh
}

// stat reads what is needed from /proc/<pid>/stat: the parent, the start
// time and whether the process has ended. The second field is the program's
// name in brackets and may itself hold brackets and spaces, so the line is
// split after the last ')'.
func stat(pid int) (parent int, started uint64, over, ok bool) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, 0, true, false
	}
	s := string(raw)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0, 0, true, false
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 20 {
		return 0, 0, true, false
	}
	parent, _ = strconv.Atoi(f[1])
	threads, _ := strconv.Atoi(f[17])
	started, _ = strconv.ParseUint(f[19], 10, 64)
	// A zombie with no other thread left is over; so is one that the kernel
	// is taking apart. A zombie first thread with others still running is not.
	over = (f[0] == "Z" && threads <= 1) || f[0] == "X"
	return parent, started, over, true
}

func gone(pid int) bool {
	_, _, over, ok := stat(pid)
	return !ok || over
}

func born(pid int) uint64 {
	_, started, _, _ := stat(pid)
	return started
}
