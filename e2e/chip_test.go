//go:build e2e && linux

package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"claimtag/internal/tpm/tpmtest"
)

var recoveryKeyRE = regexp.MustCompile(`\b(?:[0-9A-Z]{4}-){8}[0-9A-Z]{4}\b`)

// with runs the command line with secrets on file descriptors: each pair is
// a flag and what is to be read from the descriptor that the flag names.
func (w *world) with(args []string, secrets ...string) result {
	w.t.Helper()
	cmd := exec.Command(filepath.Join(binDir, "claimtag"), args...)
	for i := 0; i+1 < len(secrets); i += 2 {
		r, wr, err := os.Pipe()
		if err != nil {
			w.t.Fatal(err)
		}
		wr.WriteString(secrets[i+1] + "\n")
		wr.Close()
		defer r.Close()
		cmd.ExtraFiles = append(cmd.ExtraFiles, r)
		cmd.Args = append(cmd.Args, secrets[i], string(rune('3'+i/2)))
	}
	// Not recorded: these commands print recovery keys, which this test
	// looks for in every other place.
	return w.runCmd(cmd, "", "", false)
}

// moveTo stops the service and starts it again on the same files with
// another security chip: the vault file on another machine.
func (w *world) moveTo(chip string) {
	w.t.Helper()
	w.daemon.Process.Signal(syscall.SIGTERM)
	w.daemon.Wait()
	w.daemon = exec.Command(filepath.Join(binDir, "claimtagd"), "--agent-callers", "allow", "--tpm-device", chip)
	w.daemon.Env = w.env()
	w.daemon.Stdout, w.daemon.Stderr = w.dout, w.dout
	if err := w.daemon.Start(); err != nil {
		w.t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if res := w.run("", "", "status"); res.code == 0 {
			return
		}
		if time.Now().After(end) {
			w.t.Fatalf("the service did not start again: %s", w.dout.Bytes())
		}
	}
}

// A vault that is bound to a security chip, through the command line and
// the real service, against a software chip: made, used, carried to another
// machine, recovered there, given a new passphrase, released.
func TestSecurityChip(t *testing.T) {
	here, elsewhere := tpmtest.Swtpm(t), tpmtest.Swtpm(t)
	w := start(t, "--tpm-device", here)
	pass := fx.Passphrase
	secret := fx.Secrets[0]
	project := t.TempDir()
	var keys []string
	recovery := func(what string, res result) string {
		t.Helper()
		if res.code != 0 {
			t.Fatalf("%s failed (%d): %s", what, res.code, res.stderr)
		}
		found := recoveryKeyRE.FindAllString(res.stdout, -1)
		if len(found) != 1 || !strings.Contains(res.stdout, "Write it down now") {
			t.Fatalf("%s showed %d recovery keys:\n%s", what, len(found), res.stdout)
		}
		keys = append(keys, found[0])
		return found[0]
	}
	says := func(what string, res result, code int, words ...string) {
		t.Helper()
		all := res.stdout + res.stderr
		if res.code != code {
			t.Errorf("%s: exit %d, want %d: %s", what, res.code, code, all)
		}
		for _, word := range words {
			if !strings.Contains(all, word) {
				t.Errorf("%s does not say %q:\n%s", what, word, all)
			}
		}
		if code != 0 && recoveryKeyRE.MatchString(all) {
			t.Errorf("%s failed and still showed a recovery key", what)
		}
	}

	says("tpm status before a vault exists", w.run("", "", "tpm", "status"), 0, "none yet", "usable")

	// A recovery key is never sent into a pipe unasked, and nothing is
	// made when it is refused.
	says("init --tpm into a pipe", w.with([]string{"init", "--tpm"}, "--passphrase-fd", pass), 1, "not a terminal")
	says("status after the refused init", w.run("", "", "status"), 0, "no vault yet")

	first := recovery("init --tpm", w.with([]string{"init", "--tpm", "--allow-pipe"}, "--passphrase-fd", pass))
	w.ok(secret.Value+"\n", "", "add", secret.Name)
	says("status", w.run("", "", "status"), 0, "bound to a security chip")
	says("tpm status", w.run("", "", "tpm", "status"), 0, "bound to a security chip", "a recovery key was made", "usable")
	// doctor exits with 1 when anything fails; here only its words about the chip are looked at.
	doctor := func() string {
		res := w.run("", "", "doctor", "--project", project)
		return res.stdout + res.stderr
	}
	if out := doctor(); !strings.Contains(out, "bound to this machine's security chip: a copy of the vault file opens nowhere else") {
		t.Errorf("doctor does not say that the vault is bound:\n%s", out)
	}

	w.ok("", "", "lock")
	says("unlock with a wrong passphrase", w.run("", "a wrong passphrase FAKE", "unlock"), 1, "wrong passphrase")
	says("unlock", w.run("", pass, "unlock"), 0, "unlocked")
	if res := w.with([]string{"reveal", secret.Name, "--allow-pipe"}, "--passphrase-fd", pass); res.code != 0 || strings.TrimSpace(res.stdout) != secret.Value {
		t.Fatalf("reveal on a bound vault: exit %d, %s", res.code, res.stderr)
	}

	// The same files on another machine.
	w.moveTo(elsewhere)
	says("unlock on another machine", w.run("", pass, "unlock"), 1, "another security chip", "claimtag recover")
	// Locked, nobody can tell whose chip the vault is bound to: doctor must not claim it is this one.
	if out := doctor(); strings.Contains(out, "this machine's security chip") || !strings.Contains(out, "the vault is bound to a security chip, and this machine has one that can be used") {
		t.Errorf("doctor on another machine, with the vault locked:\n%s", out)
	}
	says("status on another machine", w.run("", "", "status"), 0, "locked")
	says("recover with a typing mistake", w.with([]string{"recover", "--allow-pipe"}, "--passphrase-fd", pass, "--recovery-key-fd", first[:len(first)-1]+"!"), 1, "not a recovery key")
	other := "0000-0000-0000-0000-0000-0000-0000-0000-"
	if res := w.with([]string{"recover", "--allow-pipe"}, "--passphrase-fd", pass, "--recovery-key-fd", other+"0000"); res.code == 0 {
		t.Fatal("recover accepted a made-up key")
	}
	says("recover with a wrong passphrase", w.with([]string{"recover", "--allow-pipe"}, "--passphrase-fd", "a wrong passphrase FAKE", "--recovery-key-fd", first), 1, "wrong passphrase or recovery key")
	says("recover into a pipe", w.with([]string{"recover"}, "--passphrase-fd", pass, "--recovery-key-fd", first), 1, "not a terminal")
	says("status after refused recoveries", w.run("", "", "status"), 0, "locked")

	// Typed in lower case and without the dashes, as a person might.
	typed := strings.ToLower(strings.ReplaceAll(first, "-", " "))
	second := recovery("recover", w.with([]string{"recover", "--allow-pipe"}, "--passphrase-fd", pass, "--recovery-key-fd", typed))
	if second == first {
		t.Fatal("recover gave the same recovery key again")
	}
	says("status after recover", w.run("", "", "status"), 0, "unlocked", "bound to a security chip")
	if res := w.with([]string{"reveal", secret.Name, "--allow-pipe"}, "--passphrase-fd", pass); res.code != 0 || strings.TrimSpace(res.stdout) != secret.Value {
		t.Fatalf("reveal after recover: exit %d, %s", res.code, res.stderr)
	}
	if res := w.run("x="+secret.Value+"\n", "", "filter"); res.code != 0 || strings.Contains(res.stdout, secret.Value) || !strings.Contains(res.stdout, "ctag_") {
		t.Fatalf("filter after recover: %q", res.stdout)
	}
	// The used key is used up.
	w.ok("", "", "lock")
	says("the old recovery key", w.with([]string{"recover", "--allow-pipe"}, "--passphrase-fd", pass, "--recovery-key-fd", first), 1, "wrong passphrase or recovery key")
	says("unlock on the new machine", w.run("", pass, "unlock"), 0, "unlocked")

	// A new passphrase, and with it a new recovery key.
	const newPass = "FAKE-another-passphrase-not-real"
	says("passphrase into a pipe", w.with([]string{"passphrase"}, "--passphrase-fd", pass, "--new-passphrase-fd", newPass), 1, "not a terminal")
	says("passphrase with a wrong current one", w.with([]string{"passphrase", "--allow-pipe"}, "--passphrase-fd", "a wrong passphrase FAKE", "--new-passphrase-fd", newPass), 1, "wrong passphrase")
	says("passphrase with a short new one", w.with([]string{"passphrase", "--allow-pipe"}, "--passphrase-fd", pass, "--new-passphrase-fd", "short"), 1, "at least")
	third := recovery("passphrase", w.with([]string{"passphrase", "--allow-pipe"}, "--passphrase-fd", pass, "--new-passphrase-fd", newPass))
	w.ok("", "", "lock")
	says("unlock with the old passphrase", w.run("", pass, "unlock"), 1, "wrong passphrase")
	says("unlock with the new passphrase", w.run("", newPass, "unlock"), 0, "unlocked")
	w.ok("", "", "lock")
	says("the recovery key of the old passphrase", w.with([]string{"recover", "--allow-pipe"}, "--passphrase-fd", newPass, "--recovery-key-fd", second), 1, "wrong passphrase or recovery key")
	// Recover on the machine it is bound to, towards the passphrase alone.
	says("recover --passphrase-only", w.with([]string{"recover", "--passphrase-only"}, "--passphrase-fd", newPass, "--recovery-key-fd", third), 0, "passphrase alone")
	says("status after recover --passphrase-only", w.run("", "", "status"), 0, "unlocked")
	if res := w.run("", "", "status"); strings.Contains(res.stdout, "security chip") {
		t.Errorf("status still speaks of the chip: %s", res.stdout)
	}
	says("recover on a vault that is not bound", w.with([]string{"recover", "--passphrase-only"}, "--passphrase-fd", newPass, "--recovery-key-fd", third), 1, "not bound")
	says("tpm unbind on a vault that is not bound", w.run("", newPass, "tpm", "unbind"), 1, "not bound")

	// Bound again and released, with the plain commands.
	fourth := recovery("tpm bind", w.with([]string{"tpm", "bind", "--allow-pipe"}, "--passphrase-fd", newPass))
	says("tpm status after tpm bind", w.run("", "", "tpm", "status"), 0, "a recovery key was made")
	says("tpm bind --no-recovery-key", w.with([]string{"tpm", "bind", "--no-recovery-key"}, "--passphrase-fd", newPass), 0, "No recovery key was made")
	says("tpm status without a recovery key", w.run("", "", "tpm", "status"), 0, "NO recovery key")
	if out := doctor(); !strings.Contains(out, "the vault has no recovery key") {
		t.Errorf("doctor does not warn that there is no recovery key:\n%s", out)
	}
	says("the key of the binding before", w.with([]string{"recover", "--passphrase-only"}, "--passphrase-fd", newPass, "--recovery-key-fd", fourth), 1, "no recovery key")
	says("tpm unbind with a wrong passphrase", w.run("", "a wrong passphrase FAKE", "tpm", "unbind"), 1, "wrong passphrase")
	says("tpm unbind", w.run("", newPass, "tpm", "unbind"), 0, "passphrase alone")
	if out := doctor(); !strings.Contains(out, "claimtag tpm bind") || strings.Contains(out, "bound to this machine's security chip:") {
		t.Errorf("doctor does not offer to bind a vault that is not bound:\n%s", out)
	}

	// Released, the vault needs no chip: on a machine that has none.
	w.moveTo("unix:" + filepath.Join(w.home, "no-chip-here"))
	says("unlock on a machine with no chip", w.run("", newPass, "unlock"), 0, "unlocked")
	says("tpm status with no chip", w.run("", "", "tpm", "status"), 0, "passphrase alone", "not usable")
	says("tpm bind with no chip", w.with([]string{"tpm", "bind", "--allow-pipe"}, "--passphrase-fd", newPass), 1, "cannot be used")
	if out := doctor(); strings.Contains(out, "claimtag tpm bind") || strings.Contains(out, "security chip") {
		t.Errorf("doctor speaks of a chip on a machine that has none:\n%s", out)
	}
	if res := w.with([]string{"reveal", secret.Name, "--allow-pipe"}, "--passphrase-fd", newPass); res.code != 0 || strings.TrimSpace(res.stdout) != secret.Value {
		t.Fatalf("reveal at the end: exit %d, %s", res.code, res.stderr)
	}

	// Nowhere but on the terminal: no recovery key and no passphrase in
	// the vault file, in the log, or in what the service printed.
	if len(keys) != 4 {
		t.Fatalf("%d recovery keys were shown, want 4", len(keys))
	}
	places := map[string][]byte{"what the service printed": w.dout.Bytes()}
	for _, name := range []string{"audit.jsonl", "vault.json"} {
		raw, err := os.ReadFile(w.path(name))
		if err != nil {
			t.Fatal(err)
		}
		places[name] = raw
	}
	for name, data := range places {
		for _, key := range keys {
			if bytes.Contains(data, []byte(key)) || bytes.Contains(data, []byte(strings.ReplaceAll(key, "-", ""))) || bytes.Contains(data, []byte(key[:14])) {
				t.Errorf("%s holds a recovery key", name)
			}
		}
		if bytes.Contains(data, []byte(newPass)) {
			t.Errorf("%s holds the new passphrase", name)
		}
	}
	w.assertClean()
}
