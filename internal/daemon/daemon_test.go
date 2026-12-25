package daemon

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	for _, op := range []string{ipc.OpAdd, ipc.OpRemove, ipc.OpMaskText, ipc.OpReveal} {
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
