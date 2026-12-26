package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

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
	if _, err := keyseal.ParseRecovery(recovery); err != nil {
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

// sealEntries returns the log's entries for requests that sealed the vault.
func sealEntries(t *testing.T, sock string) []string {
	t.Helper()
	var out []string
	for _, raw := range do(t, sock, &ipc.Request{Op: ipc.OpLog, Limit: 100}).Entries {
		var e struct{ Op, Result, Received string }
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		if e.Result == "ok" && (strings.Contains(e.Op, "init") || strings.Contains(e.Op, "tpm-") || strings.Contains(e.Op, "passphrase-change") || strings.Contains(e.Op, "seal") || strings.Contains(e.Op, "recover")) {
			out = append(out, e.Op+" -> "+e.Received)
		}
	}
	return out
}

// The command line makes the recovery key itself and shows it to the owner
// before the vault is changed. The service seals with that key and sends
// none back: a key that is made here and sent afterwards is lost when the
// answer does not arrive, and the vault would then be sealed with a key
// that nobody has seen.
func TestARecoveryKeyThatTheCallerMade(t *testing.T) {
	sock, srv := startServer(t, 0)
	first, second, third := tpmtest.New(), tpmtest.New(), tpmtest.New()
	onChip(srv, first)
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte(chipValue)})
	shown := func() []byte {
		key, err := keyseal.NewRecoveryKey()
		if err != nil {
			t.Fatal(err)
		}
		return []byte(keyseal.FormatRecovery(key))
	}
	key1, key2 := shown(), shown()
	if len(key1) != 44 || bytes.Equal(key1, key2) {
		t.Fatalf("two new keys: %d characters, equal %v", len(key1), bytes.Equal(key1, key2))
	}
	vaultFile := srv.cfg.Paths.Vault
	before, _ := os.ReadFile(vaultFile)

	// A key that cannot be read, a key for a vault that will not be bound,
	// and a key together with "no key": refused, and nothing changes.
	typo := append([]byte(nil), key1...)
	typo[len(typo)-1] ^= 1
	const newPass = "FAKE-another-passphrase-not-real"
	for what, req := range map[string]*ipc.Request{
		"a key that is too short":                  {Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass), NewRecovery: []byte("AAAA-BBBB")},
		"a key with a typing mistake":              {Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass), NewRecovery: typo},
		"a key for a vault that stays unbound":     {Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass), NewRecovery: key1},
		"a key for a vault that is being released": {Op: ipc.OpSeal, Seal: ipc.SealPassphrase, Passphrase: []byte(testPass), NewRecovery: key1},
		"a key together with a wish for none":      {Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass), NewRecovery: key1, NoRecovery: true},
	} {
		if r := do(t, sock, req); r.OK || r.Code != ipc.CodeBadRequest || len(r.Recovery) != 0 {
			t.Errorf("%s: %+v", what, r)
		}
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte("a wrong passphrase FAKE"), NewRecovery: key1}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("binding with a wrong passphrase: %+v", r)
	}
	if after, _ := os.ReadFile(vaultFile); !bytes.Equal(before, after) {
		t.Fatal("refused requests changed the vault file")
	}

	bound := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass), NewRecovery: key1})
	if !bound.OK || len(bound.Recovery) != 0 {
		t.Fatalf("binding with the caller's key: ok %v, a key of %d characters came back, %s", bound.OK, len(bound.Recovery), bound.Error)
	}
	if c := do(t, sock, &ipc.Request{Op: ipc.OpChip}).Chip; !c.Bound || !c.HasRecovery {
		t.Fatalf("chip status after binding: %+v", c)
	}
	raw, _ := os.ReadFile(vaultFile)
	log, _ := os.ReadFile(srv.cfg.Paths.Audit)
	plain := strings.ReplaceAll(string(key1), "-", "")
	for name, data := range map[string][]byte{"the vault file": raw, "the audit log": log} {
		for _, secret := range []string{string(key1), plain, plain[:16], testPass, chipValue} {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatalf("%s holds the recovery key, the passphrase or a value", name)
			}
		}
	}

	// On another machine the key that was shown opens the vault, and the
	// next key is again the caller's.
	sock, srv = restart(t, srv)
	onChip(srv, second)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)}); r.OK {
		t.Fatal("the vault opened on another machine")
	}
	rec := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key1, Seal: ipc.SealChip, NewRecovery: key2})
	if !rec.OK || len(rec.Recovery) != 0 {
		t.Fatalf("recover with the key that was shown: ok %v, %d characters came back, %s", rec.OK, len(rec.Recovery), rec.Error)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}
	// A bound vault's passphrase is changed, and it gets no new key.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass), NoRecovery: true}); !r.OK || len(r.Recovery) != 0 {
		t.Fatalf("a new passphrase without a new key: %+v", r)
	}
	if c := do(t, sock, &ipc.Request{Op: ipc.OpChip}).Chip; !c.Bound || c.HasRecovery {
		t.Fatalf("chip status after that: %+v", c)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(newPass), NewPassphrase: []byte(testPass), NewRecovery: key2}); !r.OK || len(r.Recovery) != 0 {
		t.Fatalf("the old passphrase again, with the caller's key: %+v", r)
	}
	want := []string{
		"init -> nothing",
		"tpm-bind+recovery-key -> nothing",
		"recover+tpm-bind+recovery-key -> nothing",
		"passphrase-change -> nothing",
		"passphrase-change+recovery-key -> nothing",
	}
	if got := sealEntries(t, sock); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// The first key is used up; the second one works, on a third machine.
	sock, srv = restart(t, srv)
	onChip(srv, third)
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key1, Seal: ipc.SealPassphrase}); r.OK || r.Code != ipc.CodeWrongPass {
		t.Fatalf("the first key after it was replaced: %+v", r)
	}
	srv.pass = passGate{}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key2, Seal: ipc.SealPassphrase, NewRecovery: key1}); r.OK || r.Code != ipc.CodeBadRequest {
		t.Fatalf("recover towards the passphrase alone, with a key that would open nothing: %+v", r)
	}
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key2, Seal: ipc.SealPassphrase}); !r.OK {
		t.Fatalf("the second key: %+v", r)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}
	if first.Loaded() != 0 || second.Loaded() != 0 || third.Loaded() != 0 {
		t.Error("objects were left loaded in a chip")
	}
}

// What the log calls each change of what opens the vault, and whether a
// recovery key left the service with the answer.
func TestSealingIsNamedInTheLog(t *testing.T) {
	const newPass = "FAKE-another-passphrase-not-real"
	sock, srv := startServer(t, 0)
	fake := tpmtest.New()
	onChip(srv, fake)
	steps := []struct {
		req  *ipc.Request
		want string
	}{
		{&ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip}, "init+tpm-bind+recovery-key -> recovery-key"},
		{&ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealPassphrase, Passphrase: []byte(testPass)}, "tpm-unbind -> nothing"},
		{&ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass)}, "passphrase-change -> nothing"},
		{&ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(newPass), NoRecovery: true}, "tpm-bind -> nothing"},
		{&ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(newPass)}, "seal-again+recovery-key -> recovery-key"},
		{&ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(newPass), NewPassphrase: []byte(testPass)}, "passphrase-change+recovery-key -> recovery-key"},
		{&ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealPassphrase, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass)}, "passphrase-change+tpm-unbind -> nothing"},
		{&ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(newPass), NewPassphrase: []byte(testPass)}, "passphrase-change+tpm-bind+recovery-key -> recovery-key"},
	}
	var want []string
	var last []byte
	for _, s := range steps {
		r := do(t, sock, s.req)
		if !r.OK {
			t.Fatalf("%s: %+v", s.want, r)
		}
		if strings.HasSuffix(s.want, "-> recovery-key") != (len(r.Recovery) == 44) {
			t.Fatalf("%s: a recovery key of %d characters came with the answer", s.want, len(r.Recovery))
		}
		if len(r.Recovery) > 0 {
			last = append([]byte(nil), r.Recovery...)
		}
		want = append(want, s.want)
	}
	r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: last, Seal: ipc.SealPassphrase})
	if !r.OK {
		t.Fatalf("recover: %+v", r)
	}
	want = append(want, "recover+tpm-unbind -> nothing")
	if got := sealEntries(t, sock); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A request that was refused keeps the request's own name.
	do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte("a wrong passphrase FAKE")})
	ops := logOps(t, sock)
	if last := ops[len(ops)-1]; !strings.HasPrefix(last, "seal:refused:") {
		t.Errorf("a refused request is in the log as %q", last)
	}
}

// A chip that seals and then cannot open what it sealed must not get the
// vault: the new seal is opened once before the old file is replaced.
func TestANewSealIsOpenedBeforeItReplacesTheOldOne(t *testing.T) {
	sock, srv := startServer(t, 0)
	good, other := tpmtest.New(), tpmtest.New()
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte(chipValue)})
	before, _ := os.ReadFile(srv.cfg.Paths.Vault)
	// Sealing reaches one chip and opening another: what was sealed does
	// not come back.
	asked := 0
	srv.openChip = func() (*tpm.Chip, error) {
		asked++
		if asked%2 == 1 {
			return tpm.New(good), nil
		}
		return tpm.New(other), nil
	}
	for _, req := range []*ipc.Request{
		{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)},
		{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass), NoRecovery: true},
	} {
		asked = 0
		r := do(t, sock, req)
		if r.OK || !strings.Contains(r.Error, "nothing was changed") || !strings.Contains(r.Error, "does not open") || len(r.Recovery) != 0 {
			t.Fatalf("binding to a chip that cannot open its own seal: %+v", r)
		}
		if asked != 2 {
			t.Fatalf("the chip was asked %d times, want 2: to seal and to open", asked)
		}
	}
	if after, _ := os.ReadFile(srv.cfg.Paths.Vault); !bytes.Equal(before, after) {
		t.Fatal("the vault file was changed")
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Seal != ipc.SealPassphrase || st.Locked {
		t.Fatalf("status: %+v", st)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}
	// The same at the creation of a vault: none is made.
	sock2, srv2 := startServer(t, 0)
	asked = 0
	srv2.openChip = srv.openChip
	if r := do(t, sock2, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip}); r.OK || len(r.Recovery) != 0 {
		t.Fatalf("init with a chip that cannot open its own seal: %+v", r)
	}
	if _, err := os.Stat(srv2.cfg.Paths.Vault); err == nil {
		t.Fatal("a vault file was made")
	}
	if good.Loaded() != 0 || other.Loaded() != 0 {
		t.Error("objects were left loaded in a chip")
	}
}

// What the service says when the chip does not do its part depends on
// whether there is a recovery key: it must not send the owner to a key that
// was never made, nor to the key at once when the chip may only be out of
// reach.
func TestAdviceWhenTheChipFails(t *testing.T) {
	for _, withKey := range []bool{true, false} {
		sock, srv := startServer(t, 0)
		first, second := tpmtest.New(), tpmtest.New()
		onChip(srv, first)
		if r := do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip, NoRecovery: !withKey}); !r.OK {
			t.Fatalf("init: %+v", r)
		}
		sock, srv = restart(t, srv)
		noChip(srv)
		r := do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)})
		if r.OK || !strings.Contains(r.Error, "claimtag tpm status") || strings.Contains(r.Error, "claimtag recover") != withKey {
			t.Errorf("recovery key %v, no chip: %q", withKey, r.Error)
		}
		onChip(srv, second)
		r = do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)})
		if r.OK || !strings.Contains(r.Error, "another security chip") || strings.Contains(r.Error, "claimtag recover") != withKey ||
			strings.Contains(r.Error, "No recovery key was made") == withKey {
			t.Errorf("recovery key %v, another chip: %q", withKey, r.Error)
		}
	}
}

// A request that only asks whether it would be accepted is looked at like
// the real one, and changes nothing. The command line asks before it shows
// a new recovery key, so that a command that fails shows none.
func TestCheckOnly(t *testing.T) {
	const newPass = "FAKE-another-passphrase-not-real"
	sock, srv := startServer(t, 0)
	first, second := tpmtest.New(), tpmtest.New()
	onChip(srv, first)
	vaultFile := srv.cfg.Paths.Vault
	refused := func(what string, req *ipc.Request, code string, words ...string) {
		t.Helper()
		req.Check = true
		r := do(t, sock, req)
		if r.OK || r.Code != code || len(r.Recovery) != 0 {
			t.Errorf("%s: %+v", what, r)
		}
		for _, w := range words {
			if !strings.Contains(r.Error, w) {
				t.Errorf("%s does not say %q: %s", what, w, r.Error)
			}
		}
	}
	accepted := func(what string, req *ipc.Request) {
		t.Helper()
		req.Check = true
		if r := do(t, sock, req); !r.OK || len(r.Recovery) != 0 || len(r.Value) != 0 {
			t.Fatalf("%s: %+v", what, r)
		}
	}

	// Creating a vault.
	refused("init with a short passphrase", &ipc.Request{Op: ipc.OpInit, Passphrase: []byte("short"), Seal: ipc.SealChip}, ipc.CodeBadRequest, "at least")
	refused("init with an unknown seal", &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: "x"}, ipc.CodeBadRequest)
	noChip(srv)
	refused("init for a chip that is not there", &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip}, ipc.CodeError, "cannot be used", "does not exist")
	accepted("init for the passphrase alone, with no chip", &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	onChip(srv, first)
	accepted("init for the chip", &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass), Seal: ipc.SealChip})
	if _, err := os.Stat(vaultFile); err == nil {
		t.Fatal("asking made a vault file")
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Initialized {
		t.Fatal("asking made a vault")
	}
	do(t, sock, &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)})
	do(t, sock, &ipc.Request{Op: ipc.OpAdd, Name: "KEY", Value: []byte(chipValue)})
	refused("init when there is a vault", &ipc.Request{Op: ipc.OpInit, Passphrase: []byte(testPass)}, ipc.CodeBadRequest, "already exists")
	before, _ := os.ReadFile(vaultFile)

	// Sealing it anew.
	refused("seal with a wrong passphrase", &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte("a wrong passphrase FAKE")}, ipc.CodeWrongPass)
	refused("seal with a short new passphrase", &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte("short")}, ipc.CodeBadRequest, "at least")
	noChip(srv)
	refused("seal for a chip that is not there", &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)}, ipc.CodeError, "cannot be used")
	onChip(srv, first)
	accepted("seal for the chip", &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)})
	accepted("a new passphrase", &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass)})
	if after, _ := os.ReadFile(vaultFile); !bytes.Equal(before, after) {
		t.Fatal("asking changed the vault file")
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; st.Seal != ipc.SealPassphrase || st.Locked {
		t.Fatalf("status after asking: %+v", st)
	}
	do(t, sock, &ipc.Request{Op: ipc.OpLock})
	refused("seal on a locked vault", &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)}, ipc.CodeLocked)
	do(t, sock, &ipc.Request{Op: ipc.OpUnlock, Passphrase: []byte(testPass)})

	// Recovering it on another machine, where it is locked.
	bound := do(t, sock, &ipc.Request{Op: ipc.OpSeal, Seal: ipc.SealChip, Passphrase: []byte(testPass)})
	if !bound.OK || len(bound.Recovery) != 44 {
		t.Fatalf("binding: %+v", bound.Error)
	}
	key := append([]byte(nil), bound.Recovery...)
	sock, srv = restart(t, srv)
	onChip(srv, second)
	before, _ = os.ReadFile(vaultFile)
	otherKey := []byte(keyseal.FormatRecovery(bytes.Repeat([]byte{7}, keyseal.RecoveryLen)))
	refused("recover with a key typed wrong", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key[:40], Seal: ipc.SealChip}, ipc.CodeBadRequest, "typed wrong")
	refused("recover with another key", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: otherKey, Seal: ipc.SealChip}, ipc.CodeWrongPass)
	refused("recover with a wrong passphrase", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte("a wrong passphrase FAKE"), Recovery: key, Seal: ipc.SealChip}, ipc.CodeWrongPass)
	// Asking with the recovery key is no way around the count of wrong
	// tries either: that was the third, and now nothing is looked at.
	refused("recover with another key, a third wrong try", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: otherKey, Seal: ipc.SealChip}, ipc.CodeWrongPass)
	refused("recover with the right key inside the wait", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key, Seal: ipc.SealChip}, ipc.CodeTooManyTries)
	srv.pass = passGate{}
	noChip(srv)
	refused("recover towards a chip that is not there", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key, Seal: ipc.SealChip}, ipc.CodeError, "cannot be used")
	accepted("recover towards the passphrase alone, with no chip", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key, Seal: ipc.SealPassphrase})
	onChip(srv, second)
	accepted("recover towards this machine's chip", &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key, Seal: ipc.SealChip})
	if after, _ := os.ReadFile(vaultFile); !bytes.Equal(before, after) {
		t.Fatal("asking changed the vault file")
	}
	if st := do(t, sock, &ipc.Request{Op: ipc.OpStatus}).Status; !st.Locked {
		t.Fatal("asking unlocked the vault")
	}
	// The key is not used up by asking.
	if r := do(t, sock, &ipc.Request{Op: ipc.OpRecover, Passphrase: []byte(testPass), Recovery: key, Seal: ipc.SealPassphrase}); !r.OK {
		t.Fatalf("recover after asking: %+v", r)
	}
	if value(t, sock) != chipValue {
		t.Fatal("the value changed")
	}
	accepted("on the open vault", &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass)})

	// Asking is no way around the count of wrong tries.
	clock := time.Unix(1_800_000_000, 0)
	srv.now = func() time.Time { return clock }
	for i := 0; i < freeTries; i++ {
		refused("a wrong guess", &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(fmt.Sprintf("a wrong guess %d FAKE", i)), NewPassphrase: []byte(newPass)}, ipc.CodeWrongPass)
	}
	refused("the right passphrase inside the wait", &ipc.Request{Op: ipc.OpSeal, Passphrase: []byte(testPass), NewPassphrase: []byte(newPass)}, ipc.CodeTooManyTries)

	var checks []string
	for _, line := range logOps(t, sock) {
		if strings.Contains(line, "-check:") {
			checks = append(checks, strings.SplitN(line, ":", 3)[0]+":"+strings.SplitN(line, ":", 3)[1])
		}
	}
	// Every question is in the log as a question, accepted or not.
	// A chip that cannot be used is an error, not a refusal.
	want := "init-check:refused init-check:refused init-check:error init-check:ok init-check:ok init-check:refused " +
		"seal-check:refused seal-check:refused seal-check:error seal-check:ok seal-check:ok seal-check:refused " +
		"recover-check:refused recover-check:refused recover-check:refused recover-check:refused recover-check:refused recover-check:error recover-check:ok recover-check:ok seal-check:ok " +
		"seal-check:refused seal-check:refused seal-check:refused seal-check:refused"
	if got := strings.Join(checks, " "); got != want {
		t.Errorf("the log's entries for questions:\n%s\nwant:\n%s", got, want)
	}
	if first.Loaded() != 0 || second.Loaded() != 0 {
		t.Error("objects were left loaded in a chip")
	}
}
