//go:build e2e

package e2e

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// fakeTool makes a program with an AI tool's name: a copy of the system's
// shell. A command it starts has that name among its parents, which is all
// the vault can see of a real tool.
func fakeTool(t *testing.T, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell to copy")
	}
	raw, err := os.ReadFile("/bin/sh")
	if err != nil {
		t.Skip("no /bin/sh to copy: ", err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// viaTool runs the command line as a child of the fake tool.
func (w *world) viaTool(tool, pass string, args ...string) result {
	w.t.Helper()
	// The shell runs the program as a child and waits for it: two commands,
	// so that it cannot replace itself with the first.
	script := `"$0" "$@"; exit $?`
	cmd := exec.Command(tool, append([]string{"-c", script, filepath.Join(binDir, "claimtag")}, args...)...)
	return w.runCmd(cmd, "", pass, true)
}

// Binding is the owner's approval of a destination. A program that only runs
// as the owner must not be able to give it: not through the command line, and
// not by speaking to the socket itself.
func TestBindNeedsThePassphrase(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]

	got := 0
	sink := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		got++
		io.WriteString(rw, "ok")
	}))
	defer sink.Close()
	host := strings.TrimPrefix(sink.URL, "http://")
	bind := []string{"bind", secret.Name, "--alias", "sink", "--host", host, "--scheme", "http", "--path", "/", "--header", "Authorization"}

	// No passphrase and no terminal to ask on.
	if res := w.run("", "", bind...); res.code == 0 {
		t.Fatal("bind worked without the passphrase")
	}
	if res := w.run("", "a-wrong-passphrase", bind...); res.code == 0 {
		t.Fatal("bind worked with a wrong passphrase")
	}
	// The same request sent to the socket directly, as a program would that
	// does not bother with the command line.
	b := &vault.Binding{Alias: "sink", Scheme: "http", Host: host, PathPrefix: "/", Header: "Authorization", Methods: []string{"GET", "POST"}}
	resp, err := ipc.Call(w.path("claimtagd.sock"), &ipc.Request{Op: ipc.OpBind, Name: secret.Name, Binding: b})
	if err != nil || resp.OK || resp.Code != ipc.CodeWrongPass {
		t.Fatalf("bind sent to the socket without a passphrase: %+v %v", resp, err)
	}
	if list := w.ok("", "", "list").stdout; strings.Contains(list, "sink") {
		t.Fatalf("a refused bind left a binding behind:\n%s", list)
	}
	// With no binding the broker has nowhere to send the original.
	env := w.ok("", "", "run", "--", "/usr/bin/env").stdout
	broker := ""
	for _, line := range strings.Split(env, "\n") {
		if v, ok := strings.CutPrefix(line, "CLAIMTAG_BROKER="); ok {
			broker = v
		}
	}
	if broker == "" {
		t.Fatalf("no broker address in the environment 'run' gives:\n%s", env)
	}
	mask := ""
	for _, f := range strings.Fields(w.ok("", "", "list").stdout) {
		if maskRE.MatchString(f) && mask == "" {
			mask = f
		}
	}
	req, _ := http.NewRequest("GET", strings.TrimRight(broker, "/")+"/sink/x", nil)
	req.Header.Set("Authorization", mask)
	if res, err := http.DefaultClient.Do(req); err == nil {
		res.Body.Close()
		if res.StatusCode == 200 {
			t.Error("the broker answered for an alias that was never approved")
		}
	}
	if got != 0 {
		t.Fatalf("the listener received %d request(s) for a secret nobody approved for it", got)
	}
	refused := 0
	for _, e := range w.auditLog() {
		if e.Op == "bind" && e.Result == "refused" {
			refused++
		}
	}
	if refused != 2 {
		t.Errorf("the log shows %d refused binds, want 2 (the wrong passphrase and the direct request)", refused)
	}
	// The owner, with the passphrase.
	w.ok("", fx.Passphrase, bind...)
	if list := w.ok("", "", "list").stdout; !strings.Contains(list, "sink") {
		t.Fatalf("the owner's bind is not in the list:\n%s", list)
	}
	w.assertClean()
}

// Creating the vault means choosing its passphrase. A program that an AI
// tool started is not let do that: the tool would know the passphrase, and
// with it everything that the passphrase guards afterwards.
func TestAnAIToolCannotCreateTheVault(t *testing.T) {
	tool := fakeTool(t, "claude")
	w := startStrict(t)
	if probe := w.viaTool(tool, "", "doctor", "--project", t.TempDir()); !strings.Contains(probe.stdout, "this command was started by Claude Code") {
		if runtime.GOOS == "linux" {
			t.Fatalf("a command started by a program named claude was not seen as such:\n%s", probe.stdout)
		}
		t.Skip("this system does not show who started a caller")
	}
	res := w.viaTool(tool, fx.Passphrase, "init")
	if res.code == 0 || !strings.Contains(res.stderr, "Claude Code") || !strings.Contains(res.stderr, "yourself") {
		t.Fatalf("init from a program the tool started: exit %d, %s", res.code, res.stderr)
	}
	if _, err := os.Stat(w.path("vault.json")); err == nil {
		t.Fatal("a refused init made a vault file")
	}
	if st := w.ok("", "", "status").stdout; !strings.Contains(st, "no vault") && !strings.Contains(st, "not created") && !strings.Contains(st, "claimtag init") {
		t.Fatalf("status after a refused init:\n%s", st)
	}
	refused := 0
	for _, e := range w.auditLog() {
		if e.Op == "init" && e.Result == "refused" && strings.Contains(e.Reason, "Claude Code") {
			refused++
		}
	}
	if refused != 1 {
		t.Errorf("the log shows %d refused init, want 1", refused)
	}
	// The passphrase that came with the refused request is in no file.
	if log, _ := os.ReadFile(w.path("audit.jsonl")); strings.Contains(string(log), fx.Passphrase) || strings.Contains(string(w.dout.Bytes()), fx.Passphrase) {
		t.Fatal("the passphrase of a refused init is in the log or in the service's output")
	}
}

// A program that an AI tool started is refused what only the owner may ask,
// even when it has the passphrase.
func TestProgramsStartedByAnAIToolAreRefused(t *testing.T) {
	tool := fakeTool(t, "claude")
	// Creating the vault is the owner's, and an AI tool may be what runs
	// this test. So the vault is made while the service answers every
	// caller, and the service is then started again as it is installed.
	w := start(t)
	secret := fx.Secrets[0]
	w.ok("", fx.Passphrase, "init")
	w.restart()
	// Unlocking and adding a secret are open to every program of the
	// owner, so they work even when an AI tool runs this test.
	w.ok("", fx.Passphrase, "unlock")
	w.ok(secret.Value+"\n", "", "add", secret.Name)

	// Whether the vault can see who started a caller depends on the system.
	// Linux shows it; where it is not shown the refusal cannot work, and
	// the passphrase is what holds (TestBindNeedsThePassphrase).
	if probe := w.viaTool(tool, "", "doctor", "--project", t.TempDir()); !strings.Contains(probe.stdout, "this command was started by Claude Code") {
		if runtime.GOOS == "linux" {
			t.Fatalf("a command started by a program named claude was not seen as such:\n%s", probe.stdout)
		}
		t.Skip("this system does not show who started a caller")
	}

	bind := []string{"bind", secret.Name, "--alias", "api", "--host", "api.example.com", "--path", "/v1", "--header", "Authorization"}
	for _, c := range []struct {
		what string
		args []string
		pass string
	}{
		{"bind", bind, fx.Passphrase},
		{"reveal", []string{"reveal", "--allow-pipe", secret.Name}, fx.Passphrase},
		{"remove", []string{"remove", secret.Name}, ""},
		{"lock", []string{"lock"}, ""},
	} {
		res := w.viaTool(tool, c.pass, c.args...)
		if res.code == 0 || !strings.Contains(res.stderr, "Claude Code") {
			t.Errorf("%s from a program the tool started: exit %d, %s", c.what, res.code, res.stderr)
		}
		if strings.Contains(res.stdout, secret.Value) {
			t.Fatalf("%s printed the original", c.what)
		}
	}
	// What the tool needs for its work is answered.
	if res := w.viaTool(tool, "", "list"); res.code != 0 || !strings.Contains(res.stdout, secret.Name) {
		t.Errorf("list from a program the tool started: exit %d, %s", res.code, res.stderr)
	}
	if list := w.viaTool(tool, "", "list").stdout; strings.Contains(list, "api.example.com") {
		t.Fatalf("a refused request changed the vault:\n%s", list)
	}
	refused := 0
	for _, e := range w.auditLog() {
		if e.Result == "refused" && strings.Contains(e.Reason, "Claude Code") {
			refused++
		}
	}
	if refused != 4 {
		t.Errorf("the log shows %d refusals that name the tool, want 4", refused)
	}

	// The protected list is the guard on the tools, so they may add to it
	// and not take from it.
	dir := t.TempDir()
	if res := w.viaTool(tool, "", "protect", dir); res.code != 0 {
		t.Fatalf("protect from the tool: %s", res.stderr)
	}
	if res := w.viaTool(tool, "", "unprotect", dir); res.code == 0 || !strings.Contains(res.stderr, "Claude Code") {
		t.Errorf("unprotect from the tool: exit %d, %s", res.code, res.stderr)
	}
	// Nor may they stop the vault, or start it with other options.
	for _, args := range [][]string{{"service", "uninstall"}, {"service", "install", "--broker", "127.0.0.1:7777", "--yes"}} {
		if res := w.viaTool(tool, "", args...); res.code == 0 || !strings.Contains(res.stderr, "Claude Code") {
			t.Errorf("%v from the tool: exit %d, %s", args, res.code, res.stderr)
		}
	}
	// The list names a folder with every link in its path followed.
	listed := dir
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		listed = r
	}
	if list := w.ok("", "", "protect").stdout; !strings.Contains(list, listed) {
		t.Errorf("the path is off the list:\n%s", list)
	}

	// The owner, from a terminal no AI tool controls. That cannot be shown
	// when an AI tool runs this very test, so it is tried only otherwise.
	if by := identity.AITool(identity.Self()); by != "" {
		t.Logf("this test was started by %s: the owner's own bind is tried in TestBindNeedsThePassphrase, with the switch on", by)
		w.assertClean()
		return
	}
	w.ok("", fx.Passphrase, bind...)
	w.ok("", "", "unprotect", dir)
	w.assertClean()
}
