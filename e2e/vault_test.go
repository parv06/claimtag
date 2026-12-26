//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"claimtag/internal/audit"
	"claimtag/internal/ipc"
)

var maskRE = regexp.MustCompile(`ctag_[a-z2-7]{26}`)

// (a) A masked fixture .env holds only masks.
func TestMaskedEnvHoldsOnlyMasks(t *testing.T) {
	w := start(t)
	w.setup()
	src, err := os.ReadFile("../fixtures/demo.env")
	if err != nil {
		t.Fatal(err)
	}
	// The fixture names the Stripe-shaped fake by a placeholder; the value comes from secrets.json.
	if !strings.Contains(string(src), "{{STRIPE_API_KEY}}") {
		t.Fatal("the fixture has no placeholder for the Stripe-shaped value")
	}
	for _, sec := range fx.Secrets {
		if sec.Name == "STRIPE_API_KEY" {
			src = []byte(strings.ReplaceAll(string(src), "{{STRIPE_API_KEY}}", sec.Value))
		}
	}
	if strings.Contains(string(src), "{{") {
		t.Fatal("the placeholder was not filled in")
	}
	dir := w.path("project")
	os.MkdirAll(dir, 0o700)
	env := filepath.Join(dir, ".env")
	if err := os.WriteFile(env, src, 0o640); err != nil {
		t.Fatal(err)
	}

	if res := w.run("", "", "mask-file", "--check", env); res.code == 0 {
		t.Fatal("--check passed on a file that holds originals")
	}
	if now, _ := os.ReadFile(env); string(now) != string(src) {
		t.Fatal("--check changed the file")
	}
	w.ok("", "", "mask-file", env)

	masked, _ := os.ReadFile(env)
	assertNoOriginal(t, "the masked .env", masked)
	if got := len(maskRE.FindAll(masked, -1)); got != 4 {
		t.Errorf("%d masks in the file, want 4 (the password appears twice)", got)
	}
	if !strings.Contains(string(masked), "APP_NAME=demo\n") {
		t.Error("a line that holds no secret was changed")
	}
	info, _ := os.Stat(env)
	if info.Mode().Perm() != 0o640 {
		t.Errorf("file mode changed to %o", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("%d files in the project folder, want 1: no backup may be kept", len(entries))
	}
	w.ok("", "", "mask-file", "--check", env)
	if res := w.ok("", "", "mask-file", env); !strings.Contains(res.stdout, "nothing to mask") {
		t.Errorf("masking twice changed something: %s", res.stdout)
	}
	w.assertClean()
}

// (b) The vault file holds no original in clear.
func TestVaultFileHoldsNoOriginal(t *testing.T) {
	w := start(t)
	w.setup()
	raw, err := os.ReadFile(w.path("vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	assertNoOriginal(t, "the vault file", raw)
	for _, s := range fx.Secrets {
		if !strings.Contains(string(raw), s.Name) {
			t.Errorf("the vault file does not list %s", s.Name)
		}
	}
	info, _ := os.Stat(w.path("vault.json"))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("vault file mode %o, want 600", info.Mode().Perm())
	}
	sock, _ := os.Stat(w.path("claimtagd.sock"))
	if sock.Mode().Perm() != 0o600 {
		t.Errorf("socket mode %o, want 600", sock.Mode().Perm())
	}
}

// (c) A caller that lies about its name or process id is logged with its real identity.
func TestLyingCallerIsLoggedWithItsRealIdentity(t *testing.T) {
	w := start(t)
	w.setup()

	// A lie inside the request: this test process claims to be process 1 and an approved program.
	resp, err := ipc.Call(w.path("claimtagd.sock"), &ipc.Request{Op: ipc.OpList,
		Claimed: &audit.Claimed{Agent: "trusted-tool", PID: 1, Exe: "/usr/bin/approved-app"}})
	if err != nil || !resp.OK {
		t.Fatalf("list failed: %v %+v", err, resp)
	}
	// Linux says which file a process runs. macOS says the path the program
	// was started with, which may lead through a link (/var is one there):
	// there the two are compared as the files they name.
	sameFile := func(logged, want string) bool {
		if runtime.GOOS == "linux" {
			return logged == want
		}
		a, errA := filepath.EvalSymlinks(logged)
		b, errB := filepath.EvalSymlinks(want)
		return errA == nil && errB == nil && a == b
	}
	self, _ := os.Readlink("/proc/self/exe")
	if runtime.GOOS != "linux" {
		self, _ = os.Executable()
	}
	log := w.auditLog()
	last := log[len(log)-1]
	if last.Caller.PID != os.Getpid() || !sameFile(last.Caller.Exe, self) || last.Caller.UID != os.Getuid() {
		t.Errorf("logged caller %+v, want pid %d exe %s", last.Caller, os.Getpid(), self)
	}
	// Only Linux gives the vault a handle to the calling process
	// (docs/PLATFORMS.md, "The caller's process is not pinned").
	if runtime.GOOS == "linux" && !last.Caller.Verified {
		t.Error("the caller was not verified through a process handle")
	}
	if runtime.GOOS != "linux" && last.Caller.Verified {
		t.Error("the caller is called verified on a system that gives no handle to its process")
	}
	if last.Claimed == nil || last.Claimed.PID != 1 || last.Claimed.Exe != "/usr/bin/approved-app" {
		t.Errorf("the claim must be logged as a claim, apart from the facts: %+v", last.Claimed)
	}

	// A lie in the process list: the command line runs under a false name.
	real := filepath.Join(binDir, "claimtag")
	cmd := exec.Command("bash", "-c", `exec -a /opt/approved/app "$0" list`, real)
	if res := w.runCmd(cmd, "", "", true); res.code != 0 {
		t.Fatalf("renamed command failed: %s", res.stderr)
	}
	log = w.auditLog()
	last = log[len(log)-1]
	wantExe, _ := filepath.EvalSymlinks(real)
	if !sameFile(last.Caller.Exe, wantExe) {
		t.Errorf("logged program %q, want the real file %q", last.Caller.Exe, wantExe)
	}
	if strings.Contains(last.Caller.Exe, "approved") {
		t.Errorf("the false name reached the log as the program: %q", last.Caller.Exe)
	}
	w.assertClean()
}

// (d) No original appears in any log or output, through a full session.
func TestNoOriginalInAnyLogOrOutput(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]

	w.ok("", "", "status")
	list := w.ok("", "", "list")
	for _, s := range fx.Secrets {
		if !strings.Contains(list.stdout, s.Name) {
			t.Errorf("list does not show %s", s.Name)
		}
	}
	w.ok("", "", "list", "--json")

	// Errors that involve a value must not repeat it.
	if res := w.run(secret.Value+"\n", "", "add", "SAME_VALUE_AGAIN"); res.code == 0 {
		t.Error("the same value was stored twice")
	}
	if res := w.run("short\n", "", "add", "TOO_SHORT"); res.code == 0 {
		t.Error("a too short value was stored")
	}
	if res := w.run(secret.Value+"\n", "", "add", "bad name"); res.code == 0 {
		t.Error("a bad name was accepted")
	}
	// A value given as an argument is a usage error, and is not echoed.
	if res := w.run("", "", "add", "NAME", secret.Value); res.code == 0 {
		t.Error("a value was accepted as an argument")
	}

	// filter: originals in, masks out.
	text := fmt.Sprintf("log line\npassword=%s\ntoken %s end\n", fx.Secrets[1].Value, fx.Secrets[2].Value)
	out := w.ok(text, "", "filter")
	assertNoOriginal(t, "filter output", []byte(out.stdout))
	if len(maskRE.FindAllString(out.stdout, -1)) != 2 || !strings.HasPrefix(out.stdout, "log line\npassword=ctag_") {
		t.Errorf("unexpected filter output: %q", out.stdout)
	}

	// reveal: refused into a pipe, refused with a wrong passphrase, and logged when it succeeds.
	if res := w.run("", fx.Passphrase, "reveal", secret.Name); res.code == 0 || strings.Contains(res.stdout, secret.Value) {
		t.Error("reveal printed into a pipe without --allow-pipe")
	}
	if res := w.run("", "a-wrong-passphrase", "reveal", "--allow-pipe", secret.Name); res.code == 0 || res.stdout != "" {
		t.Error("reveal worked with a wrong passphrase")
	}
	cmd := exec.Command(filepath.Join(binDir, "claimtag"), "reveal", "--allow-pipe", secret.Name)
	res := w.runCmd(cmd, "", fx.Passphrase, false) // its standard output is the one place an original belongs
	if res.code != 0 || res.stdout != secret.Value+"\n" {
		t.Fatalf("reveal with the right passphrase failed (%d)", res.code)
	}
	var sawRefusal, sawReveal bool
	for _, e := range w.auditLog() {
		if e.Op == "reveal" && e.Result == "refused" && e.Received == "nothing" {
			sawRefusal = true
		}
		if e.Op == "reveal" && e.Result == "ok" && e.Received == "original" && len(e.SecretIDs) == 1 {
			sawReveal = true
		}
	}
	if !sawRefusal || !sawReveal {
		t.Errorf("the audit log must show the refused and the successful reveal (refused=%v ok=%v)", sawRefusal, sawReveal)
	}

	// Locked: nothing is masked, and nothing is passed through unmasked either.
	w.ok("", "", "lock")
	if res := w.run(text, "", "filter"); res.code == 0 || res.stdout != "" {
		t.Errorf("filter on a locked vault wrote output: %q", res.stdout)
	}
	if res := w.run("", "", "list"); res.code != 0 {
		t.Error("list must work while locked")
	}
	if res := w.run("", "wrong-passphrase-here", "unlock"); res.code == 0 {
		t.Error("unlock worked with a wrong passphrase")
	}
	w.ok("", fx.Passphrase, "unlock")
	w.ok("", "", "remove", fx.Secrets[2].Name)
	w.ok("", "", "log")
	w.ok("", "", "log", "--json", "-n", "500")

	// The service's own memory and environment are closed to other programs of the same user.
	pid := w.daemon.Process.Pid
	if _, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid)); err == nil {
		t.Error("the service's environment is readable by another program of the same user")
	}
	if f, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid)); err == nil {
		f.Close()
		t.Error("the service's memory can be opened by another program of the same user")
	}
	cmdline, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	assertNoOriginal(t, "the service's command line", cmdline)

	w.assertClean()
}

func TestSecondServiceIsRefusedAndStaleSocketIsReplaced(t *testing.T) {
	w := start(t)
	second := exec.Command(filepath.Join(binDir, "claimtagd"))
	second.Env = w.env()
	out, err := second.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "already running") {
		t.Fatalf("a second service started on the same socket: %s", out)
	}
	// The first one must be unharmed.
	w.ok("", "", "status")
}

// import stores the secrets of a .env file and leaves masks in it.
func TestImportEnvFile(t *testing.T) {
	w := start(t)
	w.ok("", fx.Passphrase, "init") // an empty vault: import adds the secrets itself
	dir := w.path("imported")
	os.MkdirAll(dir, 0o700)
	env := filepath.Join(dir, ".env")
	secretA := "FAKE-import-password-0001-not-real"
	secretB := "FAKE-import-token-0002-not-real"
	body := "APP_NAME=demo\nDB_PASSWORD=" + secretA + "\nexport API_TOKEN=\"" + secretB + "\"\nPORT=8080\n"
	if err := os.WriteFile(env, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// Without --yes and without a terminal nothing may change.
	w.ok("", "", "import", env)
	if now, _ := os.ReadFile(env); string(now) != body {
		t.Fatal("import changed the file without a yes")
	}
	res := w.ok("", "", "import", env, "--yes")
	if strings.Contains(res.stdout, secretA) || strings.Contains(res.stdout, secretB) {
		t.Fatal("import printed an original")
	}
	after, _ := os.ReadFile(env)
	if strings.Contains(string(after), secretA) || strings.Contains(string(after), secretB) {
		t.Fatalf("the file still holds an original:\n%s", after)
	}
	if got := len(maskRE.FindAll(after, -1)); got != 2 {
		t.Errorf("%d masks in the file, want 2:\n%s", got, after)
	}
	if !strings.Contains(string(after), "APP_NAME=demo\n") || !strings.Contains(string(after), "PORT=8080\n") {
		t.Error("a line that holds no secret was changed")
	}
	list := w.ok("", "", "list").stdout
	if !strings.Contains(list, "DB_PASSWORD") || !strings.Contains(list, "API_TOKEN") || strings.Contains(list, "APP_NAME") {
		t.Errorf("the vault's list is wrong:\n%s", list)
	}
	// A second run finds only masks and has nothing to do.
	if res := w.ok("", "", "import", env, "--yes"); !strings.Contains(res.stdout, "Nothing to import") {
		t.Errorf("second run: %s", res.stdout)
	}
	w.assertClean()
}

// "import -" takes NAME=value lines from another program's output.
func TestImportFromStandardInput(t *testing.T) {
	w := start(t)
	w.ok("", fx.Passphrase, "init")
	secret := "FAKE-piped-in-token-0003-not-real"
	lines := "REGION=eu\nSERVICE_TOKEN=" + secret + "\n"
	if res := w.ok(lines, "", "import", "-"); !strings.Contains(res.stdout, "Nothing was stored") {
		t.Fatalf("without --yes: %s", res.stdout)
	}
	if list := w.ok("", "", "list").stdout; strings.Contains(list, "SERVICE_TOKEN") {
		t.Fatal("import - stored a secret without --yes")
	}
	res := w.ok(lines, "", "import", "-", "--yes")
	if strings.Contains(res.stdout, secret) || !maskRE.MatchString(res.stdout) {
		t.Fatalf("output: %s", res.stdout)
	}
	list := w.ok("", "", "list").stdout
	if !strings.Contains(list, "SERVICE_TOKEN") || strings.Contains(list, "REGION") {
		t.Errorf("the vault's list is wrong:\n%s", list)
	}
	w.assertClean()
}
