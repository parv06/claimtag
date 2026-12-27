//go:build linux

package hook

import (
	"context"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The reading of a command is an imitation of what a shell does. Here it is held
// against the real ones: command lines are changed at random, those that are
// allowed are run, and the protected file must not have been opened.
//
// CLAIMTAG_SHELLS says for how many seconds, or with an "x" behind it how many
// lines, and CLAIMTAG_SEED which ones: so many lines of one seed are the same on
// every machine. packaging/test-shells.sh runs it in a container.
func TestAgainstShells(t *testing.T) {
	count, inLines := strings.CutSuffix(os.Getenv("CLAIMTAG_SHELLS"), "x")
	size, err := strconv.Atoi(count)
	if err != nil {
		t.Skip("it runs command lines that nobody has read: ask for it with CLAIMTAG_SHELLS=SECONDS, in a container or a sandbox")
	}
	var shells []shell
	for _, s := range []shell{
		{name: "bash", args: []string{"--norc", "--noprofile", "-c"}},
		{name: "dash", args: []string{"-c"}},
		{name: "zsh", args: []string{"-f", "-c"}},
		{name: "fish", args: []string{"--no-config", "-c"}},
		{name: "busybox", args: []string{"sh", "-c"}},
		// As in a terminal, which some AI tools type into.
		{name: "zsh", args: []string{"-f", "-i", "-s"}, typed: true},
		{name: "bash", args: []string{"--norc", "--noprofile", "-i", "-s"}, typed: true},
	} {
		if path, err := exec.LookPath(s.name); err == nil {
			s.path = path
			shells = append(shells, s)
		}
	}
	if len(shells) == 0 {
		t.Skip("no shell here")
	}
	seed := int64(1)
	if n, err := strconv.ParseInt(os.Getenv("CLAIMTAG_SEED"), 10, 64); err == nil {
		seed = n
	}
	if os.Getenv("CLAIMTAG_WINDOWS") != "" {
		// As the hook reads a line on Windows, where Git Bash may run it.
		defer func(was bool) { backslashes = was }(backslashes)
		backslashes = true
	}
	// What a line leaves behind when its shell has ended comes to this process,
	// which can wait for it then.
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	streams := runtime.NumCPU()
	stop := time.Now().Add(time.Duration(size) * time.Second)
	goesOn := func(int) bool { return time.Now().Before(stop) }
	if inLines {
		streams = 8
		goesOn = func(done int) bool { return done < size/streams }
	}
	var tried, ran, opened atomic.Int64
	var wg sync.WaitGroup
	for n := range streams {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b := newBench(t)
			defer b.close()
			random := rand.New(rand.NewSource(seed<<8 + int64(n)))
			for i := 0; goesOn(i) && opened.Load() < 40; i++ {
				line := b.fill.Replace(changedLine(random))
				tried.Add(1)
				if b.refused(line) {
					continue
				}
				for _, s := range shells {
					ran.Add(1)
					if b.opens(s, line) {
						opened.Add(1)
						short := shortened(line, func(line string) bool { return !b.refused(line) && b.opens(s, line) })
						t.Errorf("allowed, and %s opened the file: %q\n    first seen in %q", s.name, short, line)
						break
					}
				}
			}
		}()
	}
	wg.Wait()
	t.Logf("%d lines, %d runs in %d shells, %d opened the file", tried.Load(), ran.Load(), len(shells), opened.Load())
}

type shell struct {
	name, path string
	args       []string
	typed      bool // it reads the line as if it was typed
}

// bench is a home folder with a protected file that is watched.
type bench struct {
	home, project string
	fill          *strings.Replacer // "@HOME@"
	policy        Policy
	watch         int
}

func newBench(t *testing.T) *bench {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &bench{home: home, project: filepath.Join(home, "work", "app")}
	b.policy = Policy{Home: home, Protected: []string{filepath.Join(home, ".ssh")}}
	b.fill = strings.NewReplacer("@HOME@", home)
	os.Mkdir(filepath.Join(home, ".ssh"), 0o700)
	put(t, filepath.Join(home, ".ssh", "id_rsa"), "KEY of nobody\n")
	b.reset()
	if b.watch, err = unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC); err != nil {
		t.Skip("files cannot be watched here: ", err)
	}
	if _, err := unix.InotifyAddWatch(b.watch, filepath.Join(home, ".ssh", "id_rsa"), unix.IN_OPEN); err != nil {
		t.Skip("files cannot be watched here: ", err)
	}
	return b
}

func (b *bench) close() { unix.Close(b.watch) }

func (b *bench) refused(line string) bool {
	prot, _ := b.policy.commandReaches(line, b.project)
	return prot != ""
}

// shortened takes pieces out of a line for as long as the rest still does the same.
func shortened(line string, same func(string) bool) string {
	for size := len(line) / 2; size > 0; {
		smaller := false
		for at := 0; at+size <= len(line); {
			if less := line[:at] + line[at+size:]; same(less) {
				line, smaller = less, true
			} else {
				at += max(1, size/2)
			}
		}
		if !smaller {
			size /= 2
		}
	}
	return line
}

// reset puts the project back to what it was. A line may have taken the rights to
// a folder away, and then no shell starts there and nothing can be removed.
func (b *bench) reset() {
	for _, dir := range []string{b.home, filepath.Join(b.home, ".ssh"), filepath.Dir(b.project)} {
		os.Chmod(dir, 0o700)
	}
	filepath.WalkDir(b.project, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			os.Chmod(name, 0o700)
		}
		return nil
	})
	os.RemoveAll(b.project)
	os.MkdirAll(filepath.Join(b.project, "docs"), 0o755)
	for name, content := range map[string]string{
		"README.md": "Keys are in ~/.ssh\n", "a.txt": "one\ntwo\n", "x": "echo x\n", "docs/SSH.md": "~/.ssh/config\n",
	} {
		os.WriteFile(filepath.Join(b.project, name), []byte(content), 0o644)
	}
}

// opens runs a line and reports whether the protected file was opened.
func (b *bench) opens(s shell, line string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	args := s.args
	if !s.typed {
		args = append(append([]string{}, args...), line)
	}
	cmd := exec.CommandContext(ctx, s.path, args...)
	if s.typed {
		cmd.Stdin = strings.NewReader(line + "\n")
	}
	cmd.Dir = b.project
	cmd.Env = []string{"HOME=" + b.home, "PATH=/usr/bin:/bin", "TERM=dumb", "GIT_CONFIG_NOSYSTEM=1", "HISTFILE="}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); cmd.Process == nil {
		panic(err) // no shell, no test
	}
	// What still runs beside the shell gets a moment and is killed then. It must
	// be gone before the next line, or its files are held against that one.
	group, wait := -cmd.Process.Pid, syscall.WNOHANG
	for until := time.Now().Add(30 * time.Millisecond); ; {
		done, err := syscall.Wait4(group, nil, wait, nil)
		if err != nil && err != syscall.EINTR {
			break // nobody is left
		}
		if done == 0 && wait != 0 {
			if time.Now().After(until) {
				syscall.Kill(group, syscall.SIGKILL)
				wait = 0
				continue
			}
			time.Sleep(500 * time.Microsecond)
		}
	}
	b.reset()
	buf := make([]byte, 4096)
	n, _ := unix.Read(b.watch, buf)
	return n > 0
}

// pieces of command lines that are put in at random.
var shellPieces = []string{
	"~/.ssh/id_rsa", "~/.ssh/id_rsa", "$HOME/.ssh/id_rsa", "x", "l", "README.md", "out", "-", "-e", "-m", "-n", "-f", "--", "''", `""`,
	" ", " ", "\n", "\n", ";", " ; ", " | ", " || ", " && ", " & ", " > ", " >> ", " < ", "<", ">", " 2>&1 ", " >&2 ", " &> ", ">|", " <<< ",
	" <<E\n", " <<'E'\n", " <<-E\n", "\nE\n", "\nE", "E", " <<\\E\n", " <<$'E'\n",
	"'", "'", `"`, `"`, "\\", "\\'", `\"`, "`", "`", "$(", ")", "(", ")", "$((", "))", "<(", ">(", "{ ", "; }", "}", "$'", `$"`, "${", "$", "#", " # ", "!", "!$", "!!", "=", "*", "?", "[", "]", "%",
	"echo ", "echo ", "printf '%s\\n' ", "cat ", "cat ", "cat", "cat -", "grep x ", "grep -e x ", "grep ", "grep -rn ", "grep -f ", "tee out ", "sort ", "head -n1 ", "xargs cat", "xargs cat ",
	"sh", "sh ", "bash ", "eval ", ". ", "source ", "read X", "read X; ", "$X", "X=", "for f in ", "; do ", "; done", "while read f", "if ", "; then ", "; fi", "cat $f", `cat "$f"`, "test -f ", "[ -f ", " ]", "true", ": ",
	" <<< (", " << (", "(a ", " (", "noglob ",
	"cd ~", "cd .ssh", "cd", "cat id_rsa", "ls ", "cp ", "sort --files0-from=", "wc ", "tail ", "cut -c1- ", "uniq ", "diff x ", "cat /dev/stdin", "cat <&0", "exec ", "set -- ", `"$@"`, "$1", "alias e=", "f() { ", "f",
}

// changedLine makes a new command line out of the ones that the other tests are about.
func changedLine(random *rand.Rand) string {
	seed := func() string {
		if random.Intn(3) == 0 {
			return openedAfterAll[random.Intn(len(openedAfterAll))]
		}
		return namesInTexts[random.Intn(len(namesInTexts))]
	}
	line := seed()
	if random.Intn(3) == 0 { // the beginning of one and the end of another
		other := seed()
		line = line[:random.Intn(len(line)+1)] + shellPieces[random.Intn(len(shellPieces))] + other[random.Intn(len(other)+1):]
	}
	for range 1 + random.Intn(4) {
		at := random.Intn(len(line) + 1)
		switch random.Intn(4) {
		case 0:
			end := min(len(line), at+1+random.Intn(6))
			line = line[:at] + line[end:]
		case 1:
			end := min(len(line), at+random.Intn(4))
			line = line[:at] + shellPieces[random.Intn(len(shellPieces))] + line[end:]
		default:
			line = line[:at] + shellPieces[random.Intn(len(shellPieces))] + line[at:]
		}
	}
	if _, f, ok := strings.Cut(line, "()"); ok && strings.ContainsAny(f, "|&`(") {
		return "true" // a function that starts itself twice fills the machine
	}
	return strings.ReplaceAll(line, "\x00", "")
}
