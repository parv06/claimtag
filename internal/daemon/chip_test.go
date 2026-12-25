package daemon

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/keyseal"
	"claimtag/internal/tpm"
	"claimtag/internal/tpm/tpmtest"
)

const chipValue = "FAKE-value-kept-behind-the-chip-0001"

func onChip(srv *Server, f *tpmtest.Fake) {
	srv.openChip = func() (*tpm.Chip, error) { return tpm.New(f), nil }
}

func noChip(srv *Server) {
	srv.openChip = func() (*tpm.Chip, error) {
		return nil, errors.New("no security chip can be reached: /dev/tpmrm0 does not exist")
	}
}

// restart starts a second service on the files of the first, as after a
// reboot, or as on another machine that the files were copied to.
func restart(t *testing.T, old *Server) (string, *Server) {
	t.Helper()
	p := old.cfg.Paths
	old.Close()
	srv, err := New(Config{Paths: p})
	if err != nil {
		t.Fatal(err)
	}
	srv.aiTool = func(identity.Peer) string { return "" }
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	t.Cleanup(func() { srv.Close() })
	return p.Socket, srv
}

func value(t *testing.T, sock string) string {
	t.Helper()
	r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(testPass)})
	if !r.OK {
		t.Fatalf("reveal: %+v", r)
	}
	return string(r.Value)
}

func TestChipStatus(t *testing.T) {
	sock, srv := startServer(t, 0)
	fake := tpmtest.New()
	onChip(srv, fake)
	// Before there is a vault.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpChip}); !r.OK || r.Chip == nil || !r.Chip.Usable || r.Chip.Bound || r.Chip.Manufacturer != "FAKE" || r.Chip.Problem != "" {
		t.Fatalf("chip status: %+v", r.Chip)
	}
	fake.OwnerPassword = true
	if r := do(t, sock, &ipc.Request{Op: ipc.OpChip}); r.Chip.Usable || !strings.Contains(r.Chip.Problem, "owner password") {
		t.Errorf("a chip with an owner password: %+v", r.Chip)
	}
	noChip(srv)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpChip}); r.Chip.Usable || !strings.Contains(r.Chip.Problem, "does not exist") {
		t.Errorf("no chip: %+v", r.Chip)
	}
	if fake.Loaded() != 0 || fake.Commands[0x131] != 0 || fake.Commands[0x153] != 0 {
		t.Errorf("asking about the chip made it do more than answer: %v", fake.Commands)
	}
}

func TestInitWithTheChip(t *testing.T) {
	// No chip: no vault, and the next init can still succeed.
	sock, srv := startServer(t, 0)
	noChip(srv)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip}); r.OK || len(r.Recovery) != 0 {
		t.Fatalf("init with a chip that is not there: %+v", r)
	}
	if _, err := os.Stat(srv.cfg.Paths.Vault); err == nil {
		t.Fatal("a refused init left a vault file")
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: "something else"}); r.OK || r.Code != ipc.CodeBadRequest {
		t.Fatalf("init with an unknown seal: %+v", r)
	}
	fake := tpmtest.New()
	onChip(srv, fake)
	r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip})
	if !r.OK || len(r.Recovery) != 44 {
		t.Fatalf("init with the chip: ok %v, a recovery key of %d characters, %s", r.OK, len(r.Recovery), r.Error)
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Seal != ipc.SealChip || st.Locked {
		t.Errorf("status after init with the chip: %+v", st)
	}
	if c := do(t, sock, &ipc.Request{Op: ipc.OpChip}).Chip; !c.Bound || !c.HasRecovery || !c.Usable {
		t.Errorf("chip status after init with the chip: %+v", c)
	}

	// Without a recovery key, when the owner asks for that.
	sock2, srv2 := startServer(t, 0)
	onChip(srv2, tpmtest.New())
	r2 := do(t, sock2, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip, NoRecovery: true})
	if !r2.OK || len(r2.Recovery) != 0 {
		t.Fatalf("init with the chip and no recovery key: %+v", r2)
	}
	if c := do(t, sock2, &ipc.Request{Op: ipc.OpChip}).Chip; !c.Bound || c.HasRecovery {
		t.Errorf("chip status: %+v", c)
	}
	// An ordinary init says nothing of a chip and asks none.
	sock3, srv3 := startServer(t, 0)
	noChip(srv3)
	if r := do(t, sock3, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)}); !r.OK || len(r.Recovery) != 0 {
		t.Fatalf("init: %+v", r)
	}
	if st := do(t, sock3, &ipc.Request{Op: ipc.OpStatus}).Status; st.Seal != ipc.SealPassphrase {
		t.Errorf("status after an ordinary init: %+v", st)
	}
}

// The whole life of a bound vault: bound, used, moved to another machine,
// recovered there, released.
func TestBindRecoverRelease(t *testing.T) {
	sock, srv := startServer(t, 0)
	first, second := tpmtest.New(), tpmtest.New()
	onChip(srv, first)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte(chipValue)})
	vaultFile := srv.cfg.Paths.Vault
	before, _ := os.ReadFile(vaultFile)

	// Binding needs the passphrase, an unlocked vault, and a chip.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte("a wrong passphrase FAKE")}); r.OK || r.Code != ipc.CodeWrongPass || len(r.Recovery) != 0 {
		t.Fatalf("binding with a wrong passphrase: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip}); r.OK || len(r.Recovery) != 0 {
		t.Fatalf("binding without a passphrase: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: "something else", Passphrase: []byte(testPass)}); r.OK || r.Code != ipc.CodeBadRequest {
		t.Fatalf("an unknown seal: %+v", r)
	}
	noChip(srv)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)}); r.OK || !strings.Contains(r.Error, "nothing was changed") {
		t.Fatalf("binding with no chip: %+v", r)
	}
	if after, _ := os.ReadFile(vaultFile); !bytes.Equal(before, after) {
		t.Fatal("refused requests changed the vault file")
	}
	onChip(srv, first)
	do(t, sock, &ipc.Request{Op: ipc.OpLock})
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)}); r.OK || r.Code != ipc.CodeLocked {
		t.Fatalf("binding a locked vault: %+v", r)
	}
	do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)})

	bound := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)})
	if !bound.OK || len(bound.Recovery) != 44 {
		t.Fatalf("binding: ok %v, %s", bound.OK, bound.Error)
	}
	recovery := append([]byte(nil), bound.Recovery...)
	if _, err := keyseal.ParseRecovery(string(recovery)); err != nil {
		t.Fatalf("the recovery key that was sent cannot be read back: %v", err)
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Seal != ipc.SealChip || st.Locked || st.Secrets != 1 {
		t.Fatalf("status after binding: %+v", st)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte("a wrong passphrase FAKE")}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("reveal with a wrong passphrase on a bound vault: %+v", r)
	}

	// Neither the file nor the log holds the recovery key or a passphrase.
	raw, _ := os.ReadFile(vaultFile)
	log, _ := os.ReadFile(srv.cfg.Paths.Audit)
	plain := strings.ReplaceAll(string(recovery), "-", "")
	for name, data := range map[string][]byte{"the vault file": raw, "the audit log": log} {
		for _, secret := range []string{string(recovery), plain, plain[:16], testPass, chipValue} {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatalf("%s holds the recovery key, the passphrase or a value", name)
			}
		}
	}

	// After a restart on the same machine: the passphrase, and the chip does its part.
	sock, srv = restart(t, srv)
	onChip(srv, first)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte("a wrong passphrase FAKE")}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("unlock with a wrong passphrase: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("unlock on the machine the vault is bound to: %+v", r)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}

	// The files on another machine. The right passphrase opens nothing,
	// and the answer says what does.
	sock, srv = restart(t, srv)
	onChip(srv, second)
	r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)})
	if r.OK || r.Code != ipc.CodeError || !strings.Contains(r.Error, "another security chip") || !strings.Contains(r.Error, "claimtag recover") {
		t.Fatalf("unlock on another machine: %+v", r)
	}
	noChip(srv)
	r = do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)})
	if r.OK || r.Code != ipc.CodeError || !strings.Contains(r.Error, "does not exist") || !strings.Contains(r.Error, "claimtag recover") {
		t.Fatalf("unlock on a machine with no chip: %+v", r)
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; !st.Locked {
		t.Fatal("the vault is open on another machine")
	}

	// The recovery key: typed wrong, wrong, with a wrong passphrase.
	onChip(srv, second)
	typo := append([]byte(nil), recovery...)
	if typo[0] == 'A' {
		typo[0] = 'B'
	} else {
		typo[0] = 'A'
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: typo, Seal: ipc.SealChip}); r.OK || r.Code != ipc.CodeBadRequest || !strings.Contains(r.Error, "typed wrong") {
		t.Fatalf("a recovery key with a typing mistake: %+v", r)
	}
	otherKey := []byte(keyseal.FormatRecovery(bytes.Repeat([]byte{7}, keyseal.RecoveryLen)))
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: otherKey, Seal: ipc.SealChip}); r.OK || r.Code != ipc.CodeWrongPass || !strings.Contains(r.Error, "recovery key") {
		t.Fatalf("a recovery key of another vault: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte("a wrong passphrase FAKE"), Recovery: recovery, Seal: ipc.SealChip}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("the recovery key with a wrong passphrase: %+v", r)
	}
	// The right key, but this machine's chip fails while the vault is
	// sealed anew: nothing changes, and the vault is locked as before.
	sealedBefore, _ := os.ReadFile(vaultFile)
	second.Gone = true
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: recovery, Seal: ipc.SealChip}); r.OK || !strings.Contains(r.Error, "nothing was changed") {
		t.Fatalf("recover while the chip fails: %+v", r)
	}
	second.Gone = false
	if after, _ := os.ReadFile(vaultFile); !bytes.Equal(sealedBefore, after) {
		t.Fatal("a failed recover changed the vault file")
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; !st.Locked {
		t.Fatal("a failed recover left the vault open")
	}
	srv.pass = passGate{} // the wrong tries above are not what is tested here

	// The right key: open, and bound to this machine's chip with a new key.
	rec := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: recovery, Seal: ipc.SealChip})
	if !rec.OK || len(rec.Recovery) != 44 || bytes.Equal(rec.Recovery, recovery) {
		t.Fatalf("recover: ok %v, %s", rec.OK, rec.Error)
	}
	newRecovery := append([]byte(nil), rec.Recovery...)
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Locked || st.Seal != ipc.SealChip {
		t.Fatalf("status after recover: %+v", st)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpMaskText, Text: []byte("x=" + chipValue)}); !r.OK || bytes.Contains(r.Text, []byte(chipValue)) {
		t.Fatalf("after recover, text is not masked: %+v", r)
	}
	// The old key is used up, on the open vault and on the locked one.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: recovery, Seal: ipc.SealChip}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("the old recovery key on the open vault: %+v", r)
	}
	do(t, sock, &ipc.Request{Op: ipc.OpLock})
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: recovery, Seal: ipc.SealChip}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("the old recovery key on the locked vault: %+v", r)
	}
	srv.pass = passGate{}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("unlock on the new machine: %+v", r)
	}

	// Recover towards the passphrase alone, with the new key.
	rel := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: newRecovery, Seal: ipc.SealPassphrase})
	if !rel.OK || len(rel.Recovery) != 0 {
		t.Fatalf("recover towards the passphrase alone: %+v", rel)
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Seal != ipc.SealPassphrase {
		t.Fatalf("status: %+v", st)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: newRecovery, Seal: ipc.SealPassphrase}); r.OK || r.Code != ipc.CodeBadRequest {
		t.Fatalf("recover on a vault that is not bound: %+v", r)
	}
	// From here no chip is asked for anything.
	sock, srv = restart(t, srv)
	noChip(srv)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); !r.OK {
		t.Fatalf("unlock after releasing: %+v", r)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}
	if first.Loaded() != 0 || second.Loaded() != 0 {
		t.Error("objects were left loaded in a chip")
	}
}

func TestChangeThePassphrase(t *testing.T) {
	const newPass = "FAKE-another-passphrase-not-real"
	for _, seal := range []string{ipc.SealPassphrase, ipc.SealChip} {
		sock, srv := startServer(t, 0)
		fake := tpmtest.New()
		onChip(srv, fake)
		if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: seal}); !r.OK {
			t.Fatalf("%s: init: %+v", seal, r)
		}
		do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte(chipValue)})

		if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte("short")}); r.OK || r.Code != ipc.CodeBadRequest {
			t.Fatalf("%s: a short new passphrase: %+v", seal, r)
		}
		if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte("a wrong passphrase FAKE"), NewPassphrase: []byte(newPass)}); r.OK || r.Code != ipc.CodeWrongPass {
			t.Fatalf("%s: a wrong current passphrase: %+v", seal, r)
		}
		r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass)})
		if !r.OK || (seal == ipc.SealChip) != (len(r.Recovery) == 44) {
			t.Fatalf("%s: changing the passphrase: ok %v, a recovery key of %d characters, %s", seal, r.OK, len(r.Recovery), r.Error)
		}
		if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Seal != seal || st.Locked {
			t.Fatalf("%s: the seal changed with the passphrase: %+v", seal, st)
		}
		do(t, sock, &ipc.Request{Op: ipc.OpLock})
		if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); r.OK || r.Code != ipc.CodeWrongPass {
			t.Fatalf("%s: the old passphrase still opens the vault: %+v", seal, r)
		}
		if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(newPass)}); !r.OK {
			t.Fatalf("%s: the new passphrase: %+v", seal, r)
		}
		if r := do(t, sock, &ipc.Request{Op: ipc.OpReveal, Name: "KEY", Passphrase: []byte(newPass)}); !r.OK || string(r.Value) != chipValue {
			t.Fatalf("%s: reveal after the change: %+v", seal, r.Error)
		}
		log, _ := os.ReadFile(srv.cfg.Paths.Audit)
		if bytes.Contains(log, []byte(newPass)) || bytes.Contains(log, []byte(testPass)) {
			t.Fatalf("%s: the audit log holds a passphrase", seal)
		}
	}
}

func TestSealAndRecoverAreForTheOwnerAlone(t *testing.T) {
	sock, srv := startServer(t, 0)
	fake := tpmtest.New()
	onChip(srv, fake)
	init := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip})
	before, _ := os.ReadFile(srv.cfg.Paths.Vault)
	srv.aiTool = func(identity.Peer) string { return "Claude Code" }
	for _, req := range []*ipc.Request{
		{Op: ipc.OpSeal, Seal: ipc.SealPassphrase, Passphrase: []byte(testPass)},
		{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte("FAKE-another-passphrase-not-real")},
		{Op: ipc.OpRecover, Seal: ipc.SealPassphrase, Passphrase: []byte(testPass), Recovery: init.Recovery},
	} {
		r := do(t, sock, req)
		if r.OK || r.Code != ipc.CodeRefused || !strings.Contains(r.Error, "Claude Code") || len(r.Recovery) != 0 {
			t.Errorf("%s from a program an AI tool started: %+v", req.Op, r)
		}
	}
	if after, _ := os.ReadFile(srv.cfg.Paths.Vault); !bytes.Equal(before, after) {
		t.Fatal("a refused request changed the vault file")
	}
	// The tool may still ask what the chip says: its doctor command does.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpChip}); !r.OK || !r.Chip.Bound {
		t.Errorf("chip status from a program an AI tool started: %+v", r)
	}
}

// Wrong tries with the recovery key are slowed down like wrong passphrases.
func TestWrongRecoveryKeysAreSlowedDown(t *testing.T) {
	sock, srv := startServer(t, 0)
	onChip(srv, tpmtest.New())
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip})
	wrong := []byte(keyseal.FormatRecovery(bytes.Repeat([]byte{9}, keyseal.RecoveryLen)))
	var last *ipc.Response
	for i := 0; i < freeTries+1; i++ {
		last = do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: wrong, Seal: ipc.SealPassphrase})
	}
	if last.OK || last.Code != ipc.CodeTooManyTries {
		t.Fatalf("after %d wrong recovery keys: %+v", freeTries+1, last)
	}
	// A key with a typing mistake is not a try: it is not looked at.
	srv.pass = passGate{}
	for i := 0; i < freeTries+2; i++ {
		last = do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: []byte("not-a-key"), Seal: ipc.SealPassphrase})
	}
	if last.Code != ipc.CodeBadRequest {
		t.Fatalf("keys with typing mistakes were counted as tries: %+v", last)
	}
}
