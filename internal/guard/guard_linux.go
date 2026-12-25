package guard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"claimtag/internal/audit"
	"claimtag/internal/fan"
	"claimtag/internal/identity"
	"claimtag/internal/proctrack"
)

// MaxLog is how large the guard's log may grow before it is put aside.
const MaxLog = 16 << 20

// DefaultLimit is the most files and folders that are marked.
const DefaultLimit = 200000

const (
	// answerWait is the longest that finding out who asks may take. It
	// takes a tenth of a millisecond; after this long the answer is no.
	answerWait = 2 * time.Second
	// answerers is how many such questions may be stuck at once.
	answerers = 8
)

// Guard is a running file-open guard.
type Guard struct {
	Config *Config
	// LogPath is where attempts are written; StatusPath is a small file
	// that says the guard is running, for "claimtag doctor" and the like.
	LogPath, StatusPath string
	// Logf is for what the guard has to say about itself.
	Logf func(format string, a ...any)
	// Limit is the most files and folders to mark; DefaultLimit when zero.
	Limit int

	w     *fan.Watch
	tr    *proctrack.Tracker
	rec   *recorder
	notes *notices // nil: folders cannot be watched for what appears in them
	self  int
	slots chan struct{} // places for questions that have not come back
	soon  chan struct{} // look through the folders now

	mu    sync.Mutex
	files map[inode]bool   // protected files, each marked itself
	dirs  map[inode]string // folders whose files are asked about, and the name the settings know each by
	said  map[string]bool
	since time.Time

	busy                       atomic.Int64 // when the batch at hand began, 0 when idle
	looking                    atomic.Int64 // when the look through the folders began, 0 when none runs
	handled                    atomic.Int64 // questions answered, of any kind
	asked, denied, noted, late atomic.Int64
	nfiles, ndirs              atomic.Int64
	cut                        atomic.Bool
}

type inode struct{ dev, ino uint64 }

// Run guards until ctx ends. ready is called once the first marks are set.
// It needs root.
func (g *Guard) Run(ctx context.Context, ready func()) error {
	if g.Limit == 0 {
		g.Limit = DefaultLimit
	}
	g.self, g.since = os.Getpid(), time.Now()
	g.files, g.dirs, g.said = map[inode]bool{}, map[inode]string{}, map[string]bool{}
	g.slots, g.soon = make(chan struct{}, answerers), make(chan struct{}, 1)

	// Mode 0640 and a folder that others can enter: the log names programs
	// and paths, which the machine's administrators may read (group adm on
	// Debian and Ubuntu), and nobody else.
	log, err := audit.OpenFile(g.LogPath, 0o640, 0o755, MaxLog)
	if err != nil {
		return fmt.Errorf("the log %s cannot be opened: %w", g.LogPath, err)
	}
	defer log.Close()
	if gid, ok := groupID("adm"); ok {
		os.Chown(g.LogPath, 0, gid)
	}
	g.rec = newRecorder(log, 5*time.Second, 8192)
	defer g.rec.close()

	w, err := fan.Open()
	if err != nil {
		return err
	}
	g.w = w
	if !w.Pidfds {
		g.Logf("this kernel gives no process handles (it is older than 5.15): a program is identified by its number alone")
	}
	every := g.Config.Rescan
	if n, err := openNotices(); err == nil {
		g.notes = n
		defer n.close()
	} else {
		if every > 5*time.Second {
			every = 5 * time.Second
		}
		g.Logf("folders cannot be watched for what appears in them (%v): a new folder, and a file that is moved into place, are found by a look every %v", err, every)
	}
	g.tr = proctrack.New(func(pid int) (string, string, bool) { return identity.ToolOf(pid, g.Config.Agents) }, g.Logf)
	defer g.tr.Close()

	g.rescan()
	mode := "enforce"
	if g.Config.Observe {
		mode = "observe (nothing is refused; what would be is logged)"
	}
	g.Logf("guarding %d file(s) in %d folder(s); mode: %s", g.nfiles.Load(), g.ndirs.Load(), mode)
	g.writeStatus()
	defer os.Remove(g.StatusPath)
	if ready != nil {
		ready()
	}

	var wg sync.WaitGroup
	done := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		select {
		case <-ctx.Done():
			notify("STOPPING=1")
			w.Close() // the kernel lets every waiting program through
		case <-done:
		}
	}()
	// Looking through the folders has a loop of its own, and nobody waits
	// for it at the end: a file system that does not answer must stop
	// neither the answers nor the stopping.
	go func() {
		scan := time.NewTicker(every)
		defer scan.Stop()
		for {
			select {
			case <-done:
				return
			case <-scan.C:
			case <-g.soon:
			}
			g.rescan()
			g.writeStatus()
		}
	}()
	if g.notes != nil {
		go g.noticeLoop()
	}
	// Tell systemd that questions are being answered. Alive means: no
	// question is at hand, or one was answered since the last time. A
	// guard that is merely kept busy stays alive; one that answers nothing
	// for a whole period is not, and then nothing is said: systemd starts
	// the guard anew, and the kernel lets the waiting programs go.
	go func() {
		defer wg.Done()
		alive := time.NewTicker(alivePeriod())
		defer alive.Stop()
		notify("READY=1")
		last, slow := int64(-1), false
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-alive.C:
				n := g.handled.Load()
				if g.busy.Load() == 0 || n != last {
					notify("WATCHDOG=1")
				}
				last = n
				if at := g.looking.Load(); at != 0 && !slow && time.Since(time.Unix(0, at)) > time.Minute {
					slow = true
					g.Logf("the look through the protected folders has not finished after a minute: a file system does not answer. Until it does, a new folder in them is not noticed")
				}
			}
		}
	}()
	defer wg.Wait()
	defer close(done)

	buf := make([]byte, 64<<10)
	for {
		evs, err := w.Read(buf)
		g.busy.Store(time.Now().UnixNano())
		for _, ev := range evs {
			g.handle(ev)
		}
		g.busy.Store(0)
		switch {
		case err == nil:
		case ctx.Err() != nil || errors.Is(err, os.ErrClosed):
			return nil
		case errors.Is(err, unix.EINTR), errors.Is(err, unix.EAGAIN):
		default:
			w.Close()
			return fmt.Errorf("the kernel's questions can no longer be read: %w", err)
		}
	}
}

// handle answers one question.
func (g *Guard) handle(ev fan.Event) {
	answered := false
	answer := func(allow bool) {
		if !answered {
			answered = true
			g.w.Answer(ev, allow)
		}
	}
	// The process handle belongs to whoever looks at the process; when
	// nobody does, it is closed here.
	pidfd := ev.Pidfd
	defer func() {
		if r := recover(); r != nil {
			answer(false) // when in doubt, no
			g.Logf("a fault while answering for process %d: %v", ev.Pid, r)
		}
		unix.Close(ev.Fd)
		if pidfd >= 0 {
			unix.Close(pidfd)
		}
		g.handled.Add(1)
	}()
	if ev.Pid == g.self {
		answer(true)
		return
	}
	var st unix.Stat_t
	if err := unix.Fstat(ev.Fd, &st); err != nil {
		answer(true)
		return
	}
	key := inode{uint64(st.Dev), st.Ino}
	path, _ := os.Readlink("/proc/self/fd/" + strconv.Itoa(ev.Fd))
	g.mu.Lock()
	protected := g.files[key]
	g.mu.Unlock()
	if !protected && st.Mode&unix.S_IFMT == unix.S_IFREG && g.covers(path) {
		// A file that appeared in a watched folder and was not seen yet:
		// this is its first open, often the one that makes it. It is
		// marked itself from now on, so that it stays protected under
		// another name too.
		protected = true
		g.markOpen(ev.Fd, key)
	}
	if !protected {
		// A neighbour of a protected file, or a file that the settings
		// take out. Not ours to judge, and not logged.
		answer(true)
		return
	}
	g.asked.Add(1)

	e := Entry{Time: time.Now().UTC().Format(time.RFC3339Nano), Event: "open", Path: path, PID: ev.Pid, UID: -1, Result: Allowed}
	if ev.Read {
		e.Event = "read"
	}
	type found struct {
		e      Entry
		refuse bool
	}
	// Who is asking. What is read for this is about a program that may be
	// hostile, so it has a time limit.
	pidfd = -1 // the look below closes it, whenever it comes back
	res, err := within(answerWait, g.slots, func() found {
		defer func() {
			if ev.Pidfd >= 0 {
				unix.Close(ev.Pidfd)
			}
		}()
		who, refuse := g.identify(ev, e)
		return found{who, refuse}
	})
	if err != nil {
		if errors.Is(err, errBusy) {
			pidfd = ev.Pidfd // it was never started
		}
		res = found{e, true}
		res.e.Reason = "who is asking could not be found out: " + err.Error()
		g.late.Add(1)
	}
	if res.refuse {
		if g.Config.Observe {
			res.e.Result = WouldDeny
			g.noted.Add(1)
		} else {
			res.e.Result = Denied
			g.denied.Add(1)
		}
	}
	answer(res.e.Result != Denied)
	g.rec.add(res.e)
}

// identify finds out which program asks and whether an AI tool started it.
func (g *Guard) identify(ev fan.Event, e Entry) (Entry, bool) {
	if ev.Pid <= 0 {
		e.Reason = "the program cannot be seen from here, so it could not be identified"
		return e, true
	}
	refuse := false
	proc := "/proc/" + strconv.Itoa(ev.Pid)
	e.Program, _ = os.Readlink(proc + "/exe")
	var owner unix.Stat_t
	if unix.Stat(proc, &owner) == nil {
		e.UID = int(owner.Uid)
	}
	for up, n := identity.ParentOf(ev.Pid), 0; up > 1 && n < 8; up, n = identity.ParentOf(up), n+1 {
		exe, _ := os.Readlink("/proc/" + strconv.Itoa(up) + "/exe")
		e.StartedBy = append(e.StartedBy, filepath.Base(exe))
	}
	if tool := g.tr.Of(ev.Pid); tool != nil {
		refuse = true
		e.Tool, e.ToolPID, e.ToolProgram = tool.Name, tool.PID, tool.Exe
		hidden, itself := tool.Name == identity.Unidentified, tool.PID == ev.Pid
		switch {
		case hidden && itself:
			e.Reason = "the system did not say in time how this program was started"
		case hidden:
			e.Reason = "started by a program of which the system did not say in time how it was started"
		case itself:
			e.Reason = "an AI tool"
		default:
			e.Reason = "started by an AI tool"
		}
	}
	// The process waits for this answer and cannot have ended by itself.
	// If it was killed meanwhile, what was just read about its number may
	// belong to another process. Only "no such process" says that: the
	// guard has no right to signal other users' programs, and "not
	// permitted" means it is there.
	if ev.Pidfd >= 0 && errors.Is(unix.PidfdSendSignal(ev.Pidfd, 0, nil, 0), unix.ESRCH) {
		refuse, e.Reason = true, "the program ended before it could be identified"
	}
	return e, refuse
}

// covers says whether an unmarked file that the kernel asked about is
// protected. The folder it is in decides, by what the folder is and not by
// what it is called now: a folder that was marked under one name stays that
// folder when it is renamed, or reached through a link.
func (g *Guard) covers(path string) bool {
	path = strings.TrimSuffix(path, " (deleted)")
	dir, name := filepath.Split(path)
	var st unix.Stat_t
	if dir != "" && unix.Stat(dir, &st) == nil {
		g.mu.Lock()
		as, known := g.dirs[inode{uint64(st.Dev), st.Ino}]
		g.mu.Unlock()
		if known {
			return g.Config.Protects(filepath.Join(as, name))
		}
	}
	return g.Config.Protects(path)
}

// markOpen marks the file behind an open file, by way of /proc, which names
// exactly that file whatever has happened to its path since.
func (g *Guard) markOpen(fd int, key inode) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.files[key] {
		return
	}
	if err := g.w.MarkFile("/proc/self/fd/" + strconv.Itoa(fd)); err != nil {
		return
	}
	g.files[key] = true
	g.nfiles.Add(1)
}

// mark marks one place for the kernel, if it is not marked yet. A mark is
// never taken away while the guard runs. It returns false when the limit
// is reached.
func (g *Guard) mark(p Place, dir bool) bool {
	if int(g.nfiles.Load()+g.ndirs.Load()) >= g.Limit {
		if !g.cut.Swap(true) {
			g.Logf("more than %d files and folders are listed: the rest is NOT protected. List fewer or smaller folders", g.Limit)
		}
		return false
	}
	// Opened without reading (O_PATH), looked at, then marked through the
	// open file: so what is marked is what was looked at, even if the name
	// is pointed elsewhere in between.
	flags := unix.O_PATH | unix.O_CLOEXEC
	if dir {
		flags |= unix.O_DIRECTORY | unix.O_NOFOLLOW
	}
	fd, err := unix.Open(p.Path, flags, 0)
	if err != nil {
		return true // gone again, or not what it was: the next look will tell
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil {
		return true
	}
	key, kind := inode{uint64(st.Dev), st.Ino}, st.Mode&unix.S_IFMT
	via := "/proc/self/fd/" + strconv.Itoa(fd)
	g.mu.Lock()
	defer g.mu.Unlock()
	switch _, known := g.dirs[key]; {
	case dir && kind == unix.S_IFDIR && !known:
		if err = g.w.MarkDir(via); err == nil {
			g.dirs[key] = p.As
			g.ndirs.Add(1)
			g.watch(via, p)
		}
	case !dir && kind == unix.S_IFREG && !g.files[key]:
		if err = g.w.MarkFile(via); err == nil {
			g.files[key] = true
			g.nfiles.Add(1)
		}
	}
	if err != nil && !errors.Is(err, os.ErrClosed) && !g.said[p.Path] {
		g.said[p.Path] = true
		g.Logf("%s could not be marked and is NOT protected: %v", p.Path, err)
	}
	return true
}

// watch asks to be told what appears in a folder.
func (g *Guard) watch(via string, p Place) {
	if g.notes == nil {
		return
	}
	err := g.notes.add(via, p)
	if errors.Is(err, unix.ENOSPC) && !g.notes.full.Swap(true) {
		g.Logf("the system's limit on watched folders is reached (fs.inotify.max_user_watches): in the other folders, a new folder and a file that is moved into place are found by the look every %v", g.Config.Rescan)
	}
}

// rescan looks through everything the settings cover and marks what is not
// marked yet. Each folder is marked before it is listed.
func (g *Guard) rescan() {
	g.looking.Store(time.Now().UnixNano())
	defer g.looking.Store(0)
	g.Config.Each(g.mark)
	if g.notes != nil {
		for _, dir := range g.Config.OnTheWay() {
			g.watch(dir, Place{dir, dir})
		}
	}
}

// noticeLoop marks what appears in the watched folders, as it appears.
func (g *Guard) noticeLoop() {
	buf := make([]byte, 64<<10)
	for {
		evs, err := g.notes.read(buf)
		if err != nil {
			return // closed: the guard is stopping
		}
		look := false
		for _, ev := range evs {
			if ev.lost {
				look = true
				continue
			}
			in, ok := g.notes.place(ev.wd)
			if !ok {
				continue
			}
			p := Place{filepath.Join(in.Path, ev.name), filepath.Join(in.As, ev.name)}
			switch {
			case ev.dir && g.Config.Protects(p.As):
				g.Config.Under(p, g.mark)
			case ev.dir:
				// Perhaps the folder that a listed path was waiting for.
				look = look || g.Config.LeadsTo(p.As)
			case g.Config.Protects(p.As):
				g.mark(p, false)
			}
		}
		if look {
			select {
			case g.soon <- struct{}{}:
			default: // a look is asked for already
			}
		}
	}
}

func (g *Guard) writeStatus() {
	if g.StatusPath == "" {
		return
	}
	mode := "enforce"
	if g.Config.Observe {
		mode = "observe"
	}
	raw, _ := json.Marshal(Status{PID: g.self, Mode: mode, Since: g.since.UTC().Format(time.RFC3339),
		Files: g.nfiles.Load(), Folders: g.ndirs.Load(), ProcessEvents: g.tr.Events(), Log: g.LogPath,
		Asked: g.asked.Load(), Denied: g.denied.Load(), NotAll: g.cut.Load(), Watched: g.notes != nil, Late: g.late.Load()})
	os.MkdirAll(filepath.Dir(g.StatusPath), 0o755)
	tmp := g.StatusPath + ".new"
	if os.WriteFile(tmp, append(raw, '\n'), 0o644) == nil {
		os.Chmod(tmp, 0o644)
		os.Rename(tmp, g.StatusPath)
	}
}

// groupID looks a group up in /etc/group, without the C library.
func groupID(name string) (int, bool) {
	raw, err := os.ReadFile("/etc/group")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Split(line, ":")
		if len(f) >= 3 && f[0] == name {
			id, err := strconv.Atoi(f[2])
			return id, err == nil
		}
	}
	return 0, false
}

// notify tells systemd about this service, when systemd started it.
func notify(state string) {
	addr := os.Getenv("NOTIFY_SOCKET")
	if addr == "" {
		return
	}
	if addr[0] == '@' {
		addr = "\x00" + addr[1:]
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: addr, Net: "unixgram"})
	if err != nil {
		return
	}
	c.Write([]byte(state))
	c.Close()
}

// alivePeriod is how often to tell systemd that the guard answers: twice
// within the time that systemd waits, or every ten seconds without one.
func alivePeriod() time.Duration {
	if usec, err := strconv.ParseInt(os.Getenv("WATCHDOG_USEC"), 10, 64); err == nil && usec >= 2000 {
		return time.Duration(usec) * time.Microsecond / 2
	}
	return 10 * time.Second
}
