package daemon

import (
	"claimtag/internal/vault"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/paths"
)

const testPass = "FAKE-test-passphrase-not-real"

func startServer(t *testing.T, idle time.Duration) (string, *Server) {
	t.Helper()
	dir, err := os.MkdirTemp("", "ctd")
	if err != nil {
		t.Fatal(err)
	}
	p := paths.Paths{Socket: filepath.Join(dir, "s"), Vault: filepath.Join(dir, "vault.json"), Audit: filepath.Join(dir, "audit.jsonl")}
	srv, err := New(Config{Paths: p, Idle: idle})
	if err != nil {
		t.Fatal(err)
	}
	// Whoever runs this test, an AI tool or not, the service sees an
	// ordinary caller. TestOwnerOnlyRequests sets the other case.
	srv.aiTool = func(identity.Peer) string { return "" }
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	t.Cleanup(func() { srv.Close(); os.RemoveAll(dir) })
	return p.Socket, srv
}

func do(t *testing.T, sock string, req *ipc.Request) *ipc.Response {
	t.Helper()
	resp, err := ipc.Call(sock, req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestLifecycleAndCodes(t *testing.T) {
	sock, _ := startServer(t, 0)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpList}); r.OK || r.Code != ipc.CodeNotInitialized {
		t.Fatalf("list before init: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte("short")}); r.OK {
		t.Fatal("a short passphrase was accepted")
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("init: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)}); r.OK {
		t.Fatal("a second init replaced the vault")
	}
	add := do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("sk_" + "test_FAKEdaemonTEST1111aaaa2222bbbb3333"), Shape: true})
	if !add.OK || !strings.HasPrefix(add.Secret.ShapeMask, "sk_test_") {
		t.Fatalf("add: %+v", add)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpLookupMask, Mask: add.Secret.Mask}); !r.OK || r.Secret.Name != "KEY" {
		t.Fatalf("lookup: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpLookupMask, Mask: "ctag_zzzzzzzzzzzzzzzzzzzzzzzzzz"}); r.OK || r.Code != ipc.CodeNotFound {
		t.Fatalf("lookup of an unknown mask: %+v", r)
	}
	text := []byte("x=sk_" + "test_FAKEdaemonTEST1111aaaa2222bbbb3333;")
	if r := do(t, sock, &ipc.Request{Op: ipc.OpMaskText, Text: text}); string(r.Text) != "x="+add.Secret.Mask+";" {
		t.Fatalf("mask-text: %q", r.Text)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpMaskText, Text: text, Shape: true}); string(r.Text) != "x="+add.Secret.ShapeMask+";" {
		t.Fatalf("mask-text with same-shape masks: %q", r.Text)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte("wrong-passphrase")}); r.OK || r.Code != ipc.CodeWrongPass || len(r.Value) != 0 {
		t.Fatalf("reveal with a wrong passphrase: code %q", r.Code)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY"}); r.OK || len(r.Value) != 0 {
		t.Fatal("reveal without a passphrase worked")
	}
	if r := do(t, sock, &ipc.Request{Op: "no-such-op"}); r.OK || r.Code != ipc.CodeBadRequest {
		t.Fatalf("unknown op: %+v", r)
	}
	do(t, sock, &ipc.Request{Op: ipc.OpLock})
	for _, op := range []string{ipc.OpAdd, ipc.OpRemove, ipc.OpMaskText, ipc.OpReveal, ipc.OpBind} {
		r := do(t, sock, &ipc.Request{Op: op, Name: "KEY", Value: []byte("another-FAKE-value-000"), Passphrase: []byte(testPass)})
		if r.OK || r.Code != ipc.CodeLocked {
			t.Errorf("%s on a locked vault: %+v", op, r.Code)
		}
	}
}

func TestIdleLock(t *testing.T) {
	sock, _ := startServer(t, 150*time.Millisecond)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Locked {
		t.Fatal("locked right after init")
	}
	time.Sleep(500 * time.Millisecond)
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; !st.Locked {
		t.Fatal("the vault did not lock itself when idle")
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("unlock after idle lock: %+v", r)
	}
}

// A service that answers another user refuses this test's own user, and its
// socket is open so that the owner can connect.
func TestOwnerIsTheOnlyUserAnswered(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("a service that answers another user is the packaged Linux install")
	}
	dir, err := os.MkdirTemp("", "ctd") // a short path: a socket's path has a length limit
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	p := paths.Paths{Socket: filepath.Join(dir, "s.sock"), Vault: filepath.Join(dir, "vault.json"), Audit: filepath.Join(dir, "audit.jsonl")}
	other := os.Getuid() + 1
	srv, err := New(Config{Paths: p, Owner: &other})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	defer srv.Close()
	if srv.OwnerUID() != other {
		t.Fatalf("owner %d", srv.OwnerUID())
	}
	info, err := os.Stat(p.Socket)
	if err != nil || info.Mode().Perm() != 0o666 {
		t.Fatalf("socket mode %v, %v", info.Mode().Perm(), err)
	}
	for _, op := range []string{ipc.OpStatus, ipc.OpList, ipc.OpMaskText} {
		resp, err := ipc.Call(p.Socket, &ipc.Request{Op: op})
		if err != nil || resp.OK || resp.Code != ipc.CodeRefused {
			t.Errorf("%s from a user who is not the owner: %+v, %v", op, resp, err)
		}
	}
	raw, _ := os.ReadFile(p.Audit)
	if !strings.Contains(string(raw), "another user") {
		t.Errorf("the refusal is not in the log: %s", raw)
	}
}

// By default the socket is for the service's own user only.
func TestSocketIsPrivateByDefault(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no access bits on a socket file; its folder is the user's own")
	}
	sock, _ := startServer(t, 0)
	info, err := os.Stat(sock)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v, %v", info.Mode().Perm(), err)
	}
}

// A vault folder that other users can open is reported in the status, and is
// not changed: it was there before the service.
func TestOpenVaultFolderIsReported(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode bits; the access-list form of this check is tested in internal/paths")
	}
	dir := filepath.Join(t.TempDir(), "shared")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o755)
	p := paths.Paths{Socket: filepath.Join(dir, "s.sock"), Vault: filepath.Join(dir, "vault.json"), Audit: filepath.Join(dir, "audit.jsonl")}
	srv, err := New(Config{Paths: p})
	if err != nil {
		t.Fatal(err)
	}
	if len(srv.warnings) != 1 || !strings.Contains(srv.warnings[0], "0755") || !strings.Contains(srv.warnings[0], dir) {
		t.Errorf("warnings: %q", srv.warnings)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o755 {
		t.Errorf("the service changed the folder's mode to %04o", info.Mode().Perm())
	}

	own := filepath.Join(t.TempDir(), "own", "claimtag")
	p = paths.Paths{Socket: filepath.Join(own, "s.sock"), Vault: filepath.Join(own, "vault.json"), Audit: filepath.Join(own, "audit.jsonl")}
	if srv, err = New(Config{Paths: p}); err != nil || len(srv.warnings) != 0 {
		t.Errorf("a folder the service created: warnings %q, error %v", srv.warnings, err)
	}
}

func logOps(t *testing.T, sock string) []string {
	t.Helper()
	var out []string
	for _, raw := range do(t, sock, &ipc.Request{Op: ipc.OpLog, Limit: 100}).Entries {
		var e struct{ Op, Result, Reason string }
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Op+":"+e.Result+":"+e.Reason)
	}
	return out
}

// A binding is the owner's approval of a destination. An unlocked vault is
// not enough to give it: every program of the user can reach the vault.
func TestBindNeedsThePassphraseAgain(t *testing.T) {
	sock, _ := startServer(t, 0)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("FAKE-value-for-the-bind-test-0001")})
	b := &vault.Binding{Alias: "api", Scheme: "https", Host: "api.example.com", PathPrefix: "/v1", Header: "Authorization", Methods: []string{"GET"}}

	if r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY", Binding: b}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("bind without the passphrase: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY", Binding: b, Passphrase: []byte("a-wrong-passphrase")}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("bind with a wrong passphrase: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpList}); len(r.Secrets) != 1 || r.Secrets[0].Binding != nil {
		t.Fatalf("a refused bind left a binding behind: %+v", r.Secrets)
	}
	r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY", Binding: b, Passphrase: []byte(testPass)})
	if !r.OK || r.Secret.Binding == nil || r.Secret.Binding.Host != "api.example.com" {
		t.Fatalf("bind with the passphrase: %+v", r)
	}
	// Taking a binding off is a change to it like any other.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY"}); r.OK {
		t.Fatal("a binding was removed without the passphrase")
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY", Passphrase: []byte(testPass)}); !r.OK || r.Secret.Binding != nil {
		t.Fatalf("removing a binding with the passphrase: %+v", r)
	}
	refused := 0
	for _, line := range logOps(t, sock) {
		if strings.HasPrefix(line, "bind:refused:") {
			refused++
		}
	}
	if refused != 3 {
		t.Errorf("the log shows %d refused binds, want 3: %q", refused, logOps(t, sock))
	}
}

// What only the owner may ask is refused to a program that an AI tool
// started, even with the right passphrase.
func TestOwnerOnlyRequests(t *testing.T) {
	sock, srv := startServer(t, 0)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("FAKE-value-for-the-owner-test-0002")})
	b := &vault.Binding{Alias: "api", Scheme: "https", Host: "api.example.com", PathPrefix: "/v1", Header: "Authorization", Methods: []string{"GET"}}

	srv.aiTool = func(identity.Peer) string { return "Claude Code" }
	for _, req := range []*ipc.Request{
		{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(testPass)},
		{Op: ipc.OpBind, Name: "KEY", Binding: b, Passphrase: []byte(testPass)},
		{Op: ipc.OpRemove, Name: "KEY"},
	} {
		r := do(t, sock, req)
		if r.OK || r.Code != ipc.CodeRefused || !strings.Contains(r.Error, "Claude Code") || len(r.Value) != 0 {
			t.Errorf("%s from a program an AI tool started: code %q, error %q", req.Op, r.Code, r.Error)
		}
	}
	// Everything else is answered as before: the tool's hook and its
	// commands need the list, the masks and the status.
	for _, req := range []*ipc.Request{
		{Op: ipc.OpStatus}, {Op: ipc.OpList}, {Op: ipc.OpMaskText, Text: []byte("x")},
		{Op: ipc.OpAdd, Name: "OTHER", Value: []byte("FAKE-another-value-for-the-test-0003")},
	} {
		if r := do(t, sock, req); !r.OK {
			t.Errorf("%s from a program an AI tool started was refused: %+v", req.Op, r)
		}
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpList}); len(r.Secrets) != 2 || r.Secrets[0].Binding != nil {
		t.Fatalf("a refused request changed the vault: %+v", r.Secrets)
	}
	refused := 0
	for _, line := range logOps(t, sock) {
		if strings.Contains(line, ":refused:") && strings.Contains(line, "Claude Code") {
			refused++
		}
	}
	if refused != 3 {
		t.Errorf("the log shows %d refusals that name the tool, want 3: %q", refused, logOps(t, sock))
	}

	// The switch for tests and for machines where every terminal is an AI
	// tool's: the caller is answered, and bind still needs the passphrase.
	srv.cfg.AllowAgentCallers = true
	if r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY", Binding: b}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("with the switch on, bind without the passphrase: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY", Binding: b, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("with the switch on, bind with the passphrase: %+v", r)
	}
}

// A program that guesses the passphrase through the socket is slowed down,
// whichever request it guesses with.
func TestWrongPassphrasesAreSlowedDown(t *testing.T) {
	sock, srv := startServer(t, 0)
	clock := time.Unix(1_800_000_000, 0)
	srv.now = func() time.Time { return clock }
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("FAKE-value-for-the-guessing-test-0004")})
	wrong := func(op string) *ipc.Response {
		return do(t, sock, &ipc.Request{Op: op, Name: "KEY", Passphrase: []byte("a-wrong-guess-" + op)})
	}
	// Three wrong tries are answered as wrong, with three different requests.
	for i, op := range []string{ipc.OpReveal, ipc.OpBind, ipc.OpReveal} {
		if r := wrong(op); r.OK || r.Code != ipc.CodeWrongPass {
			t.Fatalf("wrong try %d (%s): %+v", i+1, op, r)
		}
	}
	// From here the vault does not look at a passphrase, right or wrong.
	for _, p := range []string{"another-wrong-guess", testPass} {
		r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(p)})
		if r.OK || r.Code != ipc.CodeTooManyTries || len(r.Value) != 0 || !strings.Contains(r.Error, "wait 1 second") {
			t.Fatalf("a try inside the wait: code %q, error %q", r.Code, r.Error)
		}
	}
	// The wait doubles with each further wrong try, up to the limit.
	for _, want := range []time.Duration{2, 4, 8, 16, 30, 30} {
		clock = clock.Add(srv.pass.wait(clock))
		if r := wrong(ipc.OpReveal); r.Code != ipc.CodeWrongPass {
			t.Fatalf("a wrong try after the wait: %+v", r)
		}
		if got := srv.pass.wait(clock); got != want*time.Second {
			t.Fatalf("the wait is %v, want %v", got, want*time.Second)
		}
	}
	// What needs no passphrase is answered all along.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpList}); !r.OK {
		t.Fatalf("list during the wait: %+v", r)
	}
	// After the wait the right passphrase works and ends the count.
	clock = clock.Add(30 * time.Second)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("the right passphrase after the wait: code %q, error %q", r.Code, r.Error)
	}
	for i := 0; i < 2; i++ {
		if r := wrong(ipc.OpReveal); r.Code != ipc.CodeWrongPass {
			t.Fatalf("after a right passphrase the count did not start again: %+v", r)
		}
	}
	// Unlock is slowed down the same way, and an empty passphrase on bind is
	// a mistake and not a guess.
	do(t, sock, &ipc.Request{Op: ipc.OpLock})
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte("a-wrong-guess-to-unlock")}); r.Code != ipc.CodeWrongPass {
		t.Fatalf("third wrong try, with unlock: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); r.OK || r.Code != ipc.CodeTooManyTries {
		t.Fatalf("unlock inside the wait: %+v", r)
	}
	clock = clock.Add(time.Second)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("unlock after the wait: %+v", r)
	}
	for i := 0; i < 5; i++ {
		if r := do(t, sock, &ipc.Request{Op: ipc.OpBind, Name: "KEY"}); r.Code != ipc.CodeWrongPass {
			t.Fatalf("bind without a passphrase: %+v", r)
		}
	}
	if srv.pass.fails != 0 {
		t.Errorf("an empty passphrase was counted as a guess: %d", srv.pass.fails)
	}
}

// Unlock on a vault that is already open must not answer "yes" to any
// passphrase: that answer would count as a right one and end the count of
// wrong tries, and a guesser could go on without ever waiting.
func TestUnlockOnAnOpenVaultDoesNotEndTheCount(t *testing.T) {
	sock, srv := startServer(t, 0)
	clock := time.Unix(1_800_000_000, 0)
	srv.now = func() time.Time { return clock }
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte("FAKE-value-for-the-guessing-test-0005")})
	guess := func(n int) *ipc.Response {
		return do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(fmt.Sprintf("a-wrong-guess-%d", n))})
	}
	for round := 0; round < 3; round++ {
		for i := 0; i < 2; i++ {
			if r := guess(round*2 + i); r.OK || (round == 0 && r.Code != ipc.CodeWrongPass) {
				t.Fatalf("round %d, guess %d: %+v", round, i, r)
			}
		}
		// The vault is open. Unlock with a wrong passphrase, and with none.
		for _, p := range []string{"not-the-passphrase", ""} {
			if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(p)}); r.OK {
				t.Fatalf("round %d: unlock on an open vault accepted the passphrase %q", round, p)
			}
		}
	}
	if srv.pass.fails < freeTries {
		t.Fatalf("after twelve wrong passphrases the count is %d", srv.pass.fails)
	}
	if r := guess(99); r.Code != ipc.CodeTooManyTries {
		t.Fatalf("a guess after twelve wrong ones was looked at: code %q, error %q", r.Code, r.Error)
	}
	// The right passphrase still unlocks an open vault, and ends the count.
	clock = clock.Add(maxPassWait)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("unlock on an open vault with the right passphrase: %+v", r)
	}
	if srv.pass.fails != 0 {
		t.Errorf("the right passphrase did not end the count: %d", srv.pass.fails)
	}
}

// Ask for more of the log than one answer holds, and the newest entries come.
func TestALogLargerThanAnAnswer(t *testing.T) {
	sock, s := startServer(t, 0)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte("FAKE passphrase for a test")})
	long := strings.Repeat("a long reason ", 300)
	const written = 3000 // about 12 MiB
	for i := 1; i <= written; i++ {
		if err := s.log.Write(audit.Entry{Op: fmt.Sprint("test-", i), Result: audit.Refused, Reason: long}); err != nil {
			t.Fatal(err)
		}
	}
	entries := do(t, sock, &ipc.Request{Op: ipc.OpLog, Limit: 50000}).Entries
	if len(entries) < 1000 || len(entries) >= written {
		t.Fatalf("%d entries", len(entries))
	}
	for i, raw := range entries {
		if want := fmt.Sprintf(`"op":"test-%d"`, written-len(entries)+i+1); !strings.Contains(string(raw), want) {
			t.Fatalf("entry %d of the answer is not %s: %.120s", i, want, raw)
		}
	}
}
