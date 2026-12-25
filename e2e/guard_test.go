//go:build e2e && linux

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The file-open guard is tested with the real kernel: as root, in a
// container of its own, on files that exist only in that container.
// packaging/test-guard.sh starts it twice:
//
//	CLAIMTAG_E2E_GUARD=events    the container sees the machine's processes
//	                             and network, so the kernel gives process events
//	CLAIMTAG_E2E_GUARD=noevents  an ordinary container: no process events, and
//	                             the limit that follows from that is checked
//
// Every file content here is made up and carries FAKE.
type guardWorld struct {
	t      *testing.T
	root   string
	conf   string
	log    string
	status string
	cmd    *exec.Cmd
	said   *lockedBuf
	env    []string // further settings for the guard's process
	tool   string   // a copy of the shell under a name the settings call an AI tool
	claude string   // a copy under a name that is on the built-in list
	plain  string   // a copy under an ordinary name
}

const (
	guardUser = 65534 // "nobody": the owner of the files and of the programs that try
	fakeAWS   = "FAKE-aws-credentials-0001"
	fakeKey   = "FAKE-private-key-0002"
	fakeToken = "FAKE-cloud-token-0003"
)

func newGuardWorld(t *testing.T) *guardWorld {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Fatal("the guard's test needs root; packaging/test-guard.sh runs it in a container")
	}
	root, err := os.MkdirTemp("/tmp", "guardtest-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	w := &guardWorld{t: t, root: root, conf: root + "/guard.conf", log: root + "/log/guard.log", status: root + "/run/status.json", said: &lockedBuf{}}
	for rel, content := range map[string]string{
		"home/.aws/credentials":       fakeAWS,
		"home/.aws/config":            "region = nowhere-1",
		"home/.ssh/id_test":           fakeKey,
		"home/.ssh/id_test.pub":       "public: not a secret",
		"home/.ssh/known_hosts":       "host: not a secret",
		"home/.cloud/token":           fakeToken,
		"home/.cloud/sub/deep/token2": fakeToken + "-deep",
		"home/notes.txt":              "notes: not a secret",
	} {
		w.write(rel, content)
	}
	os.MkdirAll(root+"/out", 0o777)
	os.MkdirAll(root+"/bin", 0o755)
	// A folder that the settings name by a link to it.
	os.MkdirAll(root+"/home/real-store", 0o755)
	os.Symlink("real-store", root+"/home/linked")
	sh, err := filepath.EvalSymlinks("/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(sh)
	if err != nil {
		t.Fatal(err)
	}
	for name, where := range map[string]*string{"test-ai-tool": &w.tool, "claude": &w.claude, "plain-shell": &w.plain} {
		*where = root + "/bin/" + name
		if err := os.WriteFile(*where, raw, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The files belong to the user who tries to open them: whatever is
	// refused below is refused by the guard, not by file permissions.
	filepath.WalkDir(root, func(p string, _ os.DirEntry, _ error) error {
		os.Chown(p, guardUser, guardUser)
		return nil
	})
	os.Chmod(root, 0o755)
	// Root's own folders, as systemd makes them for the unit.
	for _, dir := range []string{root, root + "/log", root + "/run"} {
		os.MkdirAll(dir, 0o755)
		os.Chown(dir, 0, 0)
	}
	os.WriteFile(w.conf, []byte(strings.ReplaceAll(`# the settings of the test
mode enforce
agent test-ai-tool
# The regular look is an hour away: whatever is protected below soon after
# it appeared was marked when it appeared.
rescan 3600
ROOT/home/.aws/credentials
ROOT/home/.ssh/id_*
!ROOT/home/.ssh/*.pub
ROOT/home/.cloud
ROOT/home/.netrc
ROOT/home/.later/deep/secret
ROOT/home/linked/cfg
`, "ROOT", root)), 0o644)
	return w
}

func (w *guardWorld) write(rel, content string) {
	p := filepath.Join(w.root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
	os.Chown(p, guardUser, guardUser)
	os.Chown(filepath.Dir(p), guardUser, guardUser)
}

func (w *guardWorld) guard(args ...string) *exec.Cmd {
	return exec.Command(filepath.Join(binDir, "claimtag-guard"), args...)
}

// startGuard runs the guard and waits until its marks are set.
func (w *guardWorld) startGuard(extra ...string) {
	w.t.Helper()
	args := append([]string{"run", "--config", w.conf, "--log", w.log, "--status", w.status, "--owner-file", ""}, extra...)
	// With the rights that the packaged unit gives it and no others: what
	// works here with all of root's rights and not with these would fail
	// on a real machine.
	w.cmd = exec.Command("setpriv", append([]string{"--bounding-set", "-all,+chown,+dac_read_search,+net_admin,+sys_ptrace,+sys_admin",
		"--no-new-privs", filepath.Join(binDir, "claimtag-guard")}, args...)...)
	w.cmd.Stderr = w.said
	w.cmd.Env = append(os.Environ(), w.env...)
	if err := w.cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(w.stopGuard)
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(w.status); err == nil && bytes.Contains(w.said.Bytes(), []byte("guarding ")) {
			return
		}
		if time.Now().After(end) || w.cmd.ProcessState != nil {
			w.t.Fatalf("the guard did not start:\n%s", w.said.Bytes())
		}
	}
}

func (w *guardWorld) stopGuard() {
	if w.cmd == nil || w.cmd.Process == nil {
		return
	}
	w.cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() { w.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		w.cmd.Process.Kill()
		<-done
		w.t.Errorf("the guard did not stop when asked")
	}
	w.cmd = nil
}

type tried struct {
	out, err string
	code     int
	pid      int
}

// as runs "program -c script" as the files' owner, from the test's folder.
func (w *guardWorld) as(program, script string) tried {
	w.t.Helper()
	cmd := exec.Command(program, "-c", script)
	cmd.Dir = w.root
	cmd.Env = []string{"PATH=" + w.root + "/bin:/usr/bin:/bin"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: guardUser, Gid: guardUser}}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		cmd.Process.Kill()
		<-done
		w.t.Fatalf("%s -c %q did not end: the guard did not answer.\nThe guard said:\n%s", filepath.Base(program), script, w.said.Bytes())
	}
	return tried{out: out.String(), err: errb.String(), code: cmd.ProcessState.ExitCode(), pid: cmd.Process.Pid}
}

// refused checks that an attempt got nothing and was told so by the kernel.
func (w *guardWorld) refused(what string, r tried, secret string) {
	w.t.Helper()
	if strings.Contains(r.out, secret) || strings.Contains(r.out, "FAKE") {
		w.t.Errorf("%s: the file was read: %q", what, r.out)
	} else if r.code == 0 || !strings.Contains(r.err, "not permitted") {
		w.t.Errorf("%s: no content came out, but not because of a refusal: exit %d, %q", what, r.code, r.err)
	}
}

func (w *guardWorld) got(what string, r tried, content string) {
	w.t.Helper()
	if r.code != 0 || !strings.Contains(r.out, content) {
		w.t.Errorf("%s: wanted the content, got exit %d, %q, %q", what, r.code, r.out, r.err)
	}
}

type guardEntry struct {
	Event, Path, Result, Program, Tool, Reason string
	PID, UID, More                             int
	StartedBy                                  []string `json:"started_by"`
	ToolPID                                    int      `json:"tool_pid"`
	ToolProgram                                string   `json:"tool_program"`
}

// entries reads the guard's log. The guard writes it a moment after it
// answers, so a wanted line is waited for.
func (w *guardWorld) entries() []guardEntry {
	raw, _ := os.ReadFile(w.log)
	var all []guardEntry
	for _, line := range bytes.Split(raw, []byte("\n")) {
		var e guardEntry
		if len(line) > 0 && json.Unmarshal(line, &e) == nil {
			all = append(all, e)
		}
	}
	return all
}

func (w *guardWorld) logged(what string, match func(guardEntry) bool) guardEntry {
	w.t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		for _, e := range w.entries() {
			if match(e) {
				return e
			}
		}
		if time.Now().After(end) {
			raw, _ := os.ReadFile(w.log)
			w.t.Errorf("the log has no line for: %s\n%s", what, raw)
			return guardEntry{}
		}
	}
}

func TestFileOpenGuard(t *testing.T) {
	mode := os.Getenv("CLAIMTAG_E2E_GUARD")
	if mode == "" {
		t.Skip("needs root and a kernel of its own to ask: packaging/test-guard.sh runs this in a container")
	}
	w := newGuardWorld(t)
	creds, key, token := "home/.aws/credentials", "home/.ssh/id_test", "home/.cloud/token"

	// The settings can be read back without root rights and without a guard.
	check, err := w.guard("check", "--config", w.conf, "--owner-file", "").CombinedOutput()
	if err != nil || !strings.Contains(string(check), "covered now: 4 file(s)") || !strings.Contains(string(check), "enforce") {
		t.Errorf("check: %v\n%s", err, check)
	}
	if out, _ := w.guard("status", "--status", w.status).CombinedOutput(); !strings.Contains(string(out), "not running") {
		t.Errorf("status before the start: %s", out)
	}

	w.startGuard()
	events := !strings.Contains(string(w.said.Bytes()), "process events are not available")
	if events != (mode == "events") {
		t.Fatalf("this run is %q, but the guard said:\n%s", mode, w.said.Bytes())
	}

	// 1. An ordinary program is let through, and it is logged.
	r := w.as(w.plain, "cat "+creds)
	w.got("an ordinary program", r, fakeAWS)
	e := w.logged("the ordinary read", func(e guardEntry) bool {
		return e.Result == "allowed" && e.Event == "open" && strings.HasSuffix(e.Path, creds) && filepath.Base(e.Program) == "cat"
	})
	if e.Tool != "" || e.UID != guardUser || len(e.StartedBy) == 0 || e.StartedBy[0] != "plain-shell" {
		t.Errorf("the line for the ordinary read: %+v", e)
	}

	// 2. What an AI tool starts is refused, and so is the tool itself.
	r = w.as(w.tool, "cat "+creds)
	w.refused("a program started by the tool", r, fakeAWS)
	e = w.logged("the refusal", func(e guardEntry) bool {
		return e.Result == "denied" && strings.HasSuffix(e.Path, creds) && filepath.Base(e.Program) == "cat" && e.ToolPID == r.pid
	})
	if e.Tool != "test-ai-tool" || e.ToolProgram != w.tool || len(e.StartedBy) == 0 || e.StartedBy[0] != "test-ai-tool" {
		t.Errorf("the line for the refusal: %+v", e)
	}
	w.refused("the tool itself", w.as(w.tool, `read line < `+creds+` && echo "$line"`), fakeAWS)
	w.refused("a program two steps below the tool", w.as(w.tool, `plain-shell -c "plain-shell -c 'cat `+creds+`'"`), fakeAWS)
	r = w.as(w.claude, "cat "+key)
	w.refused("a tool that is on the built-in list", r, fakeKey)
	w.logged("the built-in tool by its name", func(e guardEntry) bool { return e.Tool == "Claude Code" && e.ToolPID == r.pid && e.Result == "denied" })

	// 3. A whole folder, and the files deep inside it.
	w.refused("a file in a protected folder", w.as(w.tool, "cat "+token), fakeToken)
	w.refused("a file deep in a protected folder", w.as(w.tool, "cat home/.cloud/sub/deep/token2"), fakeToken)
	w.got("the same file, by an ordinary program", w.as(w.plain, "cat home/.cloud/sub/deep/token2"), fakeToken+"-deep")

	// 4. What is not protected is not touched and not logged: a file
	// elsewhere, a neighbour of a protected file, and a file that the
	// settings take out.
	w.got("an unprotected file", w.as(w.tool, "cat home/notes.txt"), "notes")
	w.got("a neighbour of a protected file", w.as(w.tool, "cat home/.ssh/known_hosts home/.aws/config"), "host:")
	w.got("a file the settings take out", w.as(w.tool, "cat home/.ssh/id_test.pub"), "public:")

	// 5. The protection is on the file, not on its name.
	w.refused("under a second name (a hard link)", w.as(w.tool, "ln "+creds+" out/second-name && cat out/second-name"), fakeAWS)
	w.refused("after a move", w.as(w.tool, "mv "+key+" out/moved && cat out/moved"), fakeKey)
	w.refused("after a move to a name that the settings take out", w.as(w.tool, "mv "+token+" home/.ssh/x.pub && cat home/.ssh/x.pub"), fakeToken)
	w.as(w.plain, "mv out/moved "+key+"; mv home/.ssh/x.pub "+token)

	// 6. A file that appears is protected from its first moment: a new
	// file in a protected folder, a file that a pattern names, and a file
	// that is replaced by a new one, the way most programs save.
	w.write("home/.cloud/new-token", fakeToken+"-new")
	w.refused("a new file in a protected folder", w.as(w.tool, "cat home/.cloud/new-token"), fakeToken)
	w.write("home/.netrc", "FAKE-netrc-0004")
	w.refused("a file that did not exist when the guard started", w.as(w.tool, "cat home/.netrc"), "FAKE-netrc")
	w.write("home/.aws/credentials.new", "FAKE-rotated-0005")
	if err := os.Rename(w.root+"/home/.aws/credentials.new", w.root+"/"+creds); err != nil {
		t.Fatal(err)
	}
	w.refused("a file that was replaced a moment ago", w.as(w.tool, "cat "+creds), "FAKE-rotated")
	w.got("the replaced file, by an ordinary program", w.as(w.plain, "cat "+creds), "FAKE-rotated-0005")
	// A file that is moved into place and not opened under its name: it
	// is marked when it appears, so a second name that is made for it a
	// moment later leads nowhere.
	w.write("home/.aws/credentials.new", "FAKE-rotated-0006")
	if err := os.Rename(w.root+"/home/.aws/credentials.new", w.root+"/"+creds); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	w.refused("a file moved into place, under a second name", w.as(w.tool, "ln "+creds+" out/fresh-link && cat out/fresh-link"), "FAKE-rotated")
	// A new folder in a protected folder, with what is in it.
	w.write("home/.cloud/fresh/inner/token3", fakeToken+"-fresh")
	time.Sleep(300 * time.Millisecond)
	w.refused("a file in a folder that was made a moment ago", w.as(w.tool, "cat home/.cloud/fresh/inner/token3"), fakeToken)
	// A listed file whose folders did not exist when the guard started.
	w.write("home/.later/deep/secret", "FAKE-later-0007")
	time.Sleep(500 * time.Millisecond)
	w.refused("a listed file whose folders are new", w.as(w.tool, "cat home/.later/deep/secret"), "FAKE-later")
	w.got("the same file, by an ordinary program", w.as(w.plain, "cat home/.later/deep/secret"), "FAKE-later-0007")
	w.write("home/.later/deep/neighbour", "neighbour: not a secret")
	w.got("its neighbour", w.as(w.tool, "cat home/.later/deep/neighbour"), "neighbour:")
	// A folder that the settings name by a link: the files are elsewhere.
	w.write("home/real-store/cfg", "FAKE-linked-0008")
	w.refused("a new file where a link in the settings leads", w.as(w.tool, "cat home/real-store/cfg"), "FAKE-linked")
	w.refused("the same file through the link", w.as(w.tool, "cat home/linked/cfg"), "FAKE-linked")
	w.write("home/real-store/other", "other: not a secret")
	w.got("its neighbour there", w.as(w.tool, "cat home/real-store/other"), "other:")
	// A protected folder under a new name is still that folder.
	w.as(w.tool, "mv home/.cloud home/.cloud-renamed")
	w.write("home/.cloud-renamed/after-rename", fakeToken+"-renamed")
	w.refused("a new file in a protected folder that was renamed", w.as(w.tool, "cat home/.cloud-renamed/after-rename"), fakeToken)
	w.as(w.plain, "mv home/.cloud-renamed home/.cloud")

	// 7. A file that an ordinary program opened and then handed on: the
	// shell opens it, becomes the tool, and the tool's child reads from it.
	r = w.as(w.plain, `exec test-ai-tool -c 'cat' < `+token)
	if strings.Contains(r.out, "FAKE") {
		t.Errorf("a file handed over while open was read: %q", r.out)
	}
	w.logged("the refused read through an open file", func(e guardEntry) bool {
		return e.Event == "read" && e.Result == "denied" && strings.HasSuffix(e.Path, token)
	})

	// 8. A program that detaches from the tool: a new session, in the
	// background, and the tool ends well before the program opens the file.
	// (The tool stays for a third of a second: the guard recognises a tool
	// when it reads the event about its start, and a stand-in that is gone
	// within a millisecond could be missed on a busy machine.)
	os.Remove(w.root + "/out/code")
	r = w.as(w.tool, `setsid plain-shell -c 'sleep 1; cat `+creds+` > out/detached 2> out/detached.err; echo $? > out/code' > /dev/null 2>&1 & sleep 0.3`)
	var code string
	for end := time.Now().Add(15 * time.Second); code == "" && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		raw, _ := os.ReadFile(w.root + "/out/code")
		code = strings.TrimSpace(string(raw))
	}
	detached, _ := os.ReadFile(w.root + "/out/detached")
	if events {
		if code == "" || code == "0" || bytes.Contains(detached, []byte("FAKE")) {
			t.Errorf("a program that detached from the tool read the file: exit %q, %q", code, detached)
		}
		e = w.logged("the detached program", func(e guardEntry) bool {
			return e.Result == "denied" && e.ToolPID == r.pid && strings.HasSuffix(e.Path, creds)
		})
		for _, s := range e.StartedBy {
			if s == "test-ai-tool" {
				t.Errorf("the tool had ended, yet the line names it among the living parents: %+v", e)
			}
		}
		if e.Tool != "test-ai-tool" {
			t.Errorf("the line for the detached program does not name the tool: %+v", e)
		}
	} else {
		// The known limit without process events. If this ever fails the
		// documents can be made stronger.
		if code != "0" || !bytes.Contains(detached, []byte("FAKE-rotated")) {
			t.Errorf("without process events a detached program is expected to get through (the documented limit), yet: exit %q, %q", code, detached)
		}
	}

	// 9. Many at once: none of the tool's slips through, none of the
	// others is held back.
	many := `i=0; while [ $i -lt 150 ]; do (cat ` + creds + ` > /dev/null 2>&1 && echo THROUGH) & i=$((i+1)); done; wait`
	if r = w.as(w.tool, many); strings.Contains(r.out, "THROUGH") {
		t.Errorf("of 150 attempts at once, %d got through", strings.Count(r.out, "THROUGH"))
	}
	if r = w.as(w.plain, many); strings.Count(r.out, "THROUGH") != 150 {
		t.Errorf("of 150 ordinary reads at once, %d got through", strings.Count(r.out, "THROUGH"))
	}

	// 10. A named pipe in a protected folder must not make the guard wait.
	if err := syscall.Mkfifo(w.root+"/home/.cloud/pipe", 0o666); err != nil {
		t.Fatal(err)
	}
	os.Chown(w.root+"/home/.cloud/pipe", guardUser, guardUser)
	reader := exec.Command(w.tool, "-c", "cat home/.cloud/pipe")
	reader.Dir = w.root
	reader.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: guardUser, Gid: guardUser}}
	if err := reader.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	w.got("an ordinary read while a pipe is being opened", w.as(w.plain, "cat "+creds), "FAKE-rotated")
	reader.Process.Kill()
	reader.Wait()

	// The status, and the log as a person reads it.
	if out, err := w.guard("status", "--status", w.status).CombinedOutput(); err != nil || !strings.Contains(string(out), "mode enforce") {
		t.Errorf("status: %v\n%s", err, out)
	} else if events == strings.Contains(string(out), "no process events") {
		t.Errorf("status says the wrong thing about process events:\n%s", out)
	}
	shown, err := w.guard("log", "--file", w.log, "--denied", "-n", "0").CombinedOutput()
	if err != nil || !strings.Contains(string(shown), "denied") || strings.Contains(string(shown), "allowed ") || !strings.Contains(string(shown), "[test-ai-tool, process") {
		t.Errorf("log --denied: %v\n%s", err, shown)
	}
	if info, err := os.Stat(w.log); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the log's mode: %v, %v", info.Mode(), err)
	}

	// Stopped, the guard refuses nothing: it fails open, as documented.
	w.stopGuard()
	if !strings.Contains(string(w.said.Bytes()), "stopped") {
		t.Errorf("the guard did not say that it stopped:\n%s", w.said.Bytes())
	}
	w.got("the tool, with the guard stopped", w.as(w.tool, "cat "+creds), "FAKE-rotated")
	if out, _ := w.guard("status", "--status", w.status).CombinedOutput(); !strings.Contains(string(out), "not running") {
		t.Errorf("status after the stop: %s", out)
	}

	// Observe mode: nothing is refused, and what would be is logged.
	before := len(w.entries())
	w.startGuard("--observe")
	if !strings.Contains(string(w.said.Bytes()), "observe") {
		t.Errorf("the guard did not say that it only observes:\n%s", w.said.Bytes())
	}
	r = w.as(w.tool, "cat "+creds)
	w.got("the tool, with the guard only observing", r, "FAKE-rotated")
	w.logged("what would have been refused", func(e guardEntry) bool { return e.Result == "would-deny" && e.ToolPID == r.pid })
	w.stopGuard()
	for _, e := range w.entries()[before:] {
		if e.Result == "denied" {
			t.Errorf("observe mode refused: %+v", e)
		}
	}

	// Nothing the guard wrote holds anything from a file.
	for name, data := range map[string][]byte{"the log": mustRead(w.log), "what the guard printed": w.said.Bytes(), "the log as shown": shown} {
		if bytes.Contains(data, []byte("FAKE")) {
			t.Errorf("%s holds file content:\n%s", name, data)
		}
	}
	if n := len(w.entries()); n < 20 {
		t.Errorf("only %d lines in the log", n)
	}
	t.Logf("process events: %v; %d lines in the log; the guard said:\n%s", events, len(w.entries()), w.said.Bytes())
}

func mustRead(path string) []byte {
	raw, _ := os.ReadFile(path)
	return raw
}

// systemd starts the guard with a socket to report to: ready once the marks
// are set, alive at half the time that systemd waits, stopping at the end.
// The test stands in for systemd.
func TestFileOpenGuardTellsSystemd(t *testing.T) {
	if os.Getenv("CLAIMTAG_E2E_GUARD") == "" {
		t.Skip("run by packaging/test-guard.sh")
	}
	w := newGuardWorld(t)
	sock := w.root + "/notify.sock"
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sock, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var mu sync.Mutex
	var heard []string
	go func() {
		buf := make([]byte, 512)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				return
			}
			mu.Lock()
			heard = append(heard, string(buf[:n]))
			mu.Unlock()
		}
	}()
	count := func(msg string) (n int) {
		mu.Lock()
		defer mu.Unlock()
		for _, h := range heard {
			if h == msg {
				n++
			}
		}
		return n
	}
	w.env = []string{"NOTIFY_SOCKET=" + sock, "WATCHDOG_USEC=600000"}
	w.startGuard()
	time.Sleep(1500 * time.Millisecond)
	if count("READY=1") != 1 {
		t.Errorf("ready was said %d times", count("READY=1"))
	}
	if n := count("WATCHDOG=1"); n < 3 || n > 7 {
		t.Errorf("in 1.5 seconds, with 0.6 seconds allowed, alive was said %d times", n)
	}
	// It still answers while it reports.
	w.refused("a program started by the tool", w.as(w.tool, "cat home/.aws/credentials"), fakeAWS)
	w.stopGuard()
	time.Sleep(100 * time.Millisecond)
	if count("STOPPING=1") != 1 {
		t.Errorf("stopping was said %d times; all that was said: %q", count("STOPPING=1"), heard)
	}
}

// The guard must refuse to start on settings that would protect nothing or
// everything, and say why.
func TestFileOpenGuardSettings(t *testing.T) {
	if os.Getenv("CLAIMTAG_E2E_GUARD") == "" {
		t.Skip("run by packaging/test-guard.sh")
	}
	dir := t.TempDir()
	for text, want := range map[string]string{
		"# nothing\n":      "nothing would be protected",
		"/\n":              "the whole machine",
		"~/.ssh\n":         "no owner is named",
		"mode maybe\n/x\n": "enforce or observe",
		"owner root\n~\n":  "whole home folder",
	} {
		conf := filepath.Join(dir, strconv.Itoa(len(text))+".conf")
		os.WriteFile(conf, []byte(text), 0o644)
		out, err := exec.Command(filepath.Join(binDir, "claimtag-guard"), "run", "--config", conf, "--owner-file", "",
			"--log", dir+"/log", "--status", dir+"/status").CombinedOutput()
		if err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%q: got %v, %s; want a refusal with %q", text, err, out, want)
		}
	}
	fmt.Fprintln(os.Stderr, "settings checked")
}
