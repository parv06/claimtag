package identity

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// The test program run again as a caller that asks and ends: see
// TestPeerThatHasEnded.
func TestMain(m *testing.M) {
	if sock := os.Getenv("CLAIMTAG_TEST_CALL_AND_END"); sock != "" {
		c, err := net.Dial("unix", sock)
		if err != nil {
			os.Exit(3)
		}
		c.Write([]byte(`{"op":"init"}`))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestPeerIsThisProcess(t *testing.T) {
	dir, err := os.MkdirTemp("", "id")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// The caller stays on the line until it was looked at, as a program
	// does that waits for its answer.
	looked := make(chan struct{})
	defer close(looked)
	go func() {
		c, err := net.Dial("unix", path)
		if err == nil {
			defer c.Close()
			// The caller may say anything; it is not read.
			c.Write([]byte(`{"pid":1,"uid":0,"exe":"/usr/bin/approved"}`))
			<-looked
		}
	}()
	conn, err := ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, err := FromConn(conn)
	if err != nil {
		t.Fatal(err)
	}
	// The same file may be named through a link (/var and /private/var on macOS).
	resolve := func(path string) string {
		if r, err := filepath.EvalSymlinks(path); err == nil {
			return r
		}
		return path
	}
	self, _ := os.Executable()
	if p.PID != os.Getpid() || p.UID != CurrentUID() || resolve(p.Exe) != resolve(self) {
		t.Fatalf("peer = %+v, want pid %d uid %d exe %s", p, os.Getpid(), CurrentUID(), self)
	}
	// Only Linux gives a handle to the caller's process.
	if runtime.GOOS == "linux" && !p.Verified {
		t.Error("peer not verified: the kernel gave no process handle (needs Linux 6.5)")
	}
	if len(p.Parents) == 0 || p.Parents[0].PID != os.Getppid() {
		t.Errorf("parents = %+v, want first %d", p.Parents, os.Getppid())
	}
}

// The sample is real output of `lsof -nP -a -iTCP@127.0.0.1:46990 -sTCP:ESTABLISHED -Fpun`
// for one process that holds both ends of a connection, with a second process added.
func TestParseLsof(t *testing.T) {
	out := "p3801372\nu1000\nn127.0.0.1:46990->127.0.0.1:56517\nn127.0.0.1:56517->127.0.0.1:46990\np77\nu501\nn127.0.0.1:50000->127.0.0.1:56517\n"
	if pid, uid, ok := parseLsof(out, "127.0.0.1:46990", "127.0.0.1:56517"); !ok || pid != 3801372 || uid != 1000 {
		t.Errorf("first process: %d %d %v", pid, uid, ok)
	}
	if pid, uid, ok := parseLsof(out, "127.0.0.1:50000", "127.0.0.1:56517"); !ok || pid != 77 || uid != 501 {
		t.Errorf("second process: %d %d %v", pid, uid, ok)
	}
	// The service's own end has the addresses the other way round and belongs to nobody else.
	if _, _, ok := parseLsof("p9\nu501\nn127.0.0.1:56517->127.0.0.1:46990\n", "127.0.0.1:46990", "127.0.0.1:56517"); ok {
		t.Error("the service's end of the connection was taken for the caller")
	}
	for _, bad := range []string{"", "n127.0.0.1:46990->127.0.0.1:56517\n", "p12\nn127.0.0.1:46990->127.0.0.1:56517\n", "garbage\n\n"} {
		if _, _, ok := parseLsof(bad, "127.0.0.1:46990", "127.0.0.1:56517"); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestFindTCPOwner(t *testing.T) {
	row := func(lip [4]byte, lport int, rip [4]byte, rport int, pid uint32) []byte {
		b := make([]byte, 24)
		b[0] = 5 // state: established
		copy(b[4:8], lip[:])
		b[8], b[9] = byte(lport>>8), byte(lport)
		copy(b[12:16], rip[:])
		b[16], b[17] = byte(rport>>8), byte(rport)
		b[20], b[21], b[22], b[23] = byte(pid), byte(pid>>8), byte(pid>>16), byte(pid>>24)
		return b
	}
	lo := [4]byte{127, 0, 0, 1}
	table := []byte{3, 0, 0, 0}
	table = append(table, row(lo, 8080, lo, 46990, 111)...)                 // the service's end
	table = append(table, row(lo, 46990, lo, 8080, 70000)...)               // the caller's end
	table = append(table, row([4]byte{10, 0, 0, 5}, 46990, lo, 8080, 9)...) // same ports, other address
	from := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 46990}
	to := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}
	if pid, ok := findTCPOwner(table, from, to); !ok || pid != 70000 {
		t.Errorf("pid %d, found %v; want 70000", pid, ok)
	}
	if _, ok := findTCPOwner(table, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}, to); ok {
		t.Error("found a connection that is not in the table")
	}
	// A table that claims more rows than it holds must not be read past its end.
	if _, ok := findTCPOwner([]byte{9, 0, 0, 0, 1, 2, 3}, from, to); ok {
		t.Error("read past the end of a short table")
	}
}

// A caller that asks and hangs up at once must never come out as a caller
// without a process: such a one has no program and no parents, and so
// would pass for a program that no AI tool started. Either the system still
// says who it was, or the lookup fails and the service turns it away.
func TestPeerThatHangsUpAtOnce(t *testing.T) {
	dir, err := os.MkdirTemp("", "id")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte(`{"op":"init"}`))
	c.Close() // gone before the service has taken the call
	conn, err := ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, err := FromConn(conn)
	if err != nil {
		t.Logf("turned away: %v", err)
		return
	}
	if p.PID != os.Getpid() || p.Exe == "" {
		t.Fatalf("a caller that hung up at once was let through as %+v", p)
	}
}

// The same for a caller whose whole process has ended and is forgotten by
// the system before the service looks: a program that an AI tool started
// can do exactly this. Nothing about it can be read any more, and it must be
// turned away, not taken for a caller that nothing is known against.
func TestPeerThatHasEnded(t *testing.T) {
	dir, err := os.MkdirTemp("", "id")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	caller := exec.Command(os.Args[0])
	caller.Env = append(os.Environ(), "CLAIMTAG_TEST_CALL_AND_END="+path)
	if err := caller.Run(); err != nil { // has ended, and is collected, when this returns
		t.Fatalf("the caller did not run: %v", err)
	}
	// With a time limit: on Windows the call of a process that has ended is
	// dropped before the service can take it. Without the limit the first
	// run on Windows waited here until the whole test run was stopped.
	ln.SetDeadline(time.Now().Add(15 * time.Second))
	conn, err := ln.AcceptUnix()
	if err != nil {
		var timeout net.Error
		if runtime.GOOS == "windows" && errors.As(err, &timeout) && timeout.Timeout() {
			// Nothing arrived, so there is nobody who could be let through.
			t.Log("the call of the ended process never reached the listener: Windows dropped it")
			return
		}
		t.Fatal(err)
	}
	defer conn.Close()
	p, err := FromConn(conn)
	if err == nil {
		t.Fatalf("a caller that has ended was let through as %+v (an AI tool behind it: %q)", p, AITool(p))
	}
	t.Logf("turned away: %v", err)
	if p.Exe != "" || len(p.Parents) != 0 || p.Verified {
		t.Errorf("what was returned with the error describes some process: %+v", p)
	}
}

// The short name stands in for a program file that could not be read. It is
// never kept beside one: whoever reads the log could not tell which of the
// two to believe.
func TestNoProcessIsDescribedByBothAFileAndAName(t *testing.T) {
	self := Self()
	if self.Exe == "" {
		t.Errorf("this process's own program file could not be read: %+v", self)
	}
	for _, pr := range append([]Proc{{PID: self.PID, Exe: self.Exe, Name: self.Name}}, self.Parents...) {
		if pr.Exe != "" && pr.Name != "" {
			t.Errorf("process %d has the program file %q and the name %q", pr.PID, pr.Exe, pr.Name)
		}
	}
}
