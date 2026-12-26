//go:build e2e

// Package e2e runs the built programs against each other, the way a user would.
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"claimtag/internal/leakscan"
)

type fixture struct {
	Passphrase string `json:"passphrase"`
	Secrets    []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"secrets"`
}

var (
	binDir string
	fx     fixture
)

func TestMain(m *testing.M) {
	if actAsTool() {
		return // this copy of the program stood in for an AI tool
	}
	raw, err := os.ReadFile("../fixtures/secrets.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binDir, err = os.MkdirTemp("", "ctbin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if dir := os.Getenv("CLAIMTAG_E2E_BIN"); dir != "" {
		binDir = dir // test installed binaries instead of building
	} else {
		build := exec.Command("go", "build", "-o", binDir+"/", "./cmd/...")
		build.Dir = ".."
		if out, err := build.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "build failed: %v\n%s", err, out)
			os.Exit(1)
		}
	}
	code := m.Run()
	if os.Getenv("CLAIMTAG_E2E_BIN") == "" {
		os.RemoveAll(binDir)
	}
	os.Exit(code)
}

// world is one running service with its own folder, and a record of
// everything any program printed.
type world struct {
	t      *testing.T
	home   string
	daemon *exec.Cmd
	mu     sync.Mutex
	output bytes.Buffer // everything printed by the service and by every command
	dout   *lockedBuf
	// searchPath, when set, is the PATH that commands run with: a test
	// that looks at which programs are installed must not depend on this
	// machine's own.
	searchPath string
	// extraEnv is added to the environment of every command.
	extraEnv []string
}

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) Bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.b.Bytes()...)
}

// start runs a service that also answers a caller an AI tool started, and
// that sends an original to a server on this machine whoever started it:
// this test may itself be run by an AI tool, and the servers that stand in
// for an API run inside it. startStrict keeps both refusals on.
func start(t *testing.T, extraArgs ...string) *world {
	t.Helper()
	return startStrict(t, append([]string{"--agent-callers", "allow", "--agent-listeners", "allow"}, extraArgs...)...)
}

func startStrict(t *testing.T, extraArgs ...string) *world {
	t.Helper()
	// A short path: a Unix socket path may have 107 characters at most.
	home, err := os.MkdirTemp("", "ct")
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, home: home, dout: &lockedBuf{}}
	w.daemon = exec.Command(filepath.Join(binDir, "claimtagd"), extraArgs...)
	w.daemon.Env = w.env()
	w.daemon.Stdout, w.daemon.Stderr = w.dout, w.dout
	if err := w.daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		w.daemon.Process.Signal(syscall.SIGTERM)
		w.daemon.Wait()
		os.RemoveAll(home)
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(home, "claimtagd.sock")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the service did not start: %s", w.dout.Bytes())
		}
		time.Sleep(20 * time.Millisecond)
	}
	return w
}

// restart stops the service and starts another on the same files, as after
// a reboot. The vault is locked afterwards.
func (w *world) restart(args ...string) {
	w.t.Helper()
	w.daemon.Process.Signal(syscall.SIGTERM)
	w.daemon.Wait()
	sock := filepath.Join(w.home, "claimtagd.sock")
	os.Remove(sock)
	w.daemon = exec.Command(filepath.Join(binDir, "claimtagd"), args...)
	w.daemon.Env = w.env()
	w.daemon.Stdout, w.daemon.Stderr = w.dout, w.dout
	if err := w.daemon.Start(); err != nil {
		w.t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			return
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("the service did not start again: %s", w.dout.Bytes())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (w *world) env() []string {
	path := os.Getenv("PATH")
	if w.searchPath != "" {
		path = w.searchPath
	}
	return append([]string{"CLAIMTAG_HOME=" + w.home, "PATH=" + path, "HOME=" + w.home, "LANG=C.UTF-8"}, w.extraEnv...)
}

type result struct {
	stdout, stderr string
	code           int
}

// run executes the command line. stdin is given as standard input; pass, when
// not empty, is supplied on file descriptor 3.
func (w *world) run(stdin, pass string, args ...string) result {
	w.t.Helper()
	return w.runCmd(exec.Command(filepath.Join(binDir, "claimtag"), args...), stdin, pass, true)
}

func (w *world) runCmd(cmd *exec.Cmd, stdin, pass string, record bool) result {
	w.t.Helper()
	cmd.Env = w.env()
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if pass != "" {
		r, wr, err := os.Pipe()
		if err != nil {
			w.t.Fatal(err)
		}
		wr.WriteString(pass + "\n")
		wr.Close()
		defer r.Close()
		cmd.ExtraFiles = []*os.File{r}
		cmd.Args = append(cmd.Args, "--passphrase-fd", "3")
	}
	err := cmd.Run()
	res := result{stdout: out.String(), stderr: errb.String()}
	if ee, ok := err.(*exec.ExitError); ok {
		res.code = ee.ExitCode()
	} else if err != nil {
		w.t.Fatalf("could not run %v: %v", cmd.Args, err)
	}
	w.mu.Lock()
	// Only what the programs printed is recorded. The command line is not: one
	// test passes a fake value as an argument on purpose, to see that it is refused
	// and not repeated.
	if record {
		w.output.WriteString(res.stdout)
	}
	w.output.WriteString(res.stderr)
	w.mu.Unlock()
	return res
}

func (w *world) ok(stdin, pass string, args ...string) result {
	w.t.Helper()
	res := w.run(stdin, pass, args...)
	if res.code != 0 {
		w.t.Fatalf("claimtag %s failed (%d): %s", strings.Join(args, " "), res.code, res.stderr)
	}
	return res
}

// setup creates the vault and adds every fixture secret.
func (w *world) setup() {
	w.t.Helper()
	w.ok("", fx.Passphrase, "init")
	for _, s := range fx.Secrets {
		w.ok(s.Value+"\n", "", "add", s.Name)
	}
}

func (w *world) path(name string) string { return filepath.Join(w.home, name) }

type logEntry struct {
	Op     string `json:"op"`
	Result string `json:"result"`
	Reason string `json:"reason"`
	Caller struct {
		PID      int    `json:"pid"`
		UID      int    `json:"uid"`
		Exe      string `json:"exe"`
		Verified bool   `json:"verified"`
	} `json:"caller"`
	Claimed *struct {
		Agent string `json:"agent"`
		PID   int    `json:"pid"`
		Exe   string `json:"exe"`
	} `json:"claimed"`
	SecretIDs []string `json:"secret_ids"`
	Received  string   `json:"received"`
	Dest      *struct {
		Alias  string `json:"alias"`
		Host   string `json:"host"`
		Method string `json:"method"`
		Status int    `json:"status"`
	} `json:"dest"`
}

func (w *world) auditLog() []logEntry {
	w.t.Helper()
	raw, err := os.ReadFile(w.path("audit.jsonl"))
	if err != nil {
		w.t.Fatal(err)
	}
	var out []logEntry
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var e logEntry
		if err := json.Unmarshal(line, &e); err != nil {
			w.t.Fatalf("audit line is not JSON: %s", line)
		}
		out = append(out, e)
	}
	return out
}

// assertNoOriginal fails if any fixture secret, or the passphrase, appears in
// data in clear or in an ordinary encoding.
func assertNoOriginal(t *testing.T, what string, data []byte) {
	t.Helper()
	for _, s := range fx.Secrets {
		if found := leakscan.Find(data, []byte(s.Value)); len(found) > 0 {
			t.Errorf("%s contains the original of %s (as %v)", what, s.Name, found)
		}
	}
	if found := leakscan.Find(data, []byte(fx.Passphrase)); len(found) > 0 {
		t.Errorf("%s contains the passphrase (as %v)", what, found)
	}
}

// assertClean checks every place this world wrote to.
func (w *world) assertClean() {
	w.t.Helper()
	w.mu.Lock()
	printed := append([]byte(nil), w.output.Bytes()...)
	w.mu.Unlock()
	assertNoOriginal(w.t, "the output of the commands", printed)
	assertNoOriginal(w.t, "the output of the service", w.dout.Bytes())
	for _, name := range []string{"audit.jsonl", "vault.json"} {
		raw, err := os.ReadFile(w.path(name))
		if err != nil {
			w.t.Fatal(err)
		}
		assertNoOriginal(w.t, name, raw)
	}
}
