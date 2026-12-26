package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"claimtag/internal/keyseal"
	"claimtag/internal/tpm"
	"claimtag/internal/tpm/tpmtest"
)

// A changed passphrase, and what an old copy of the file is still good for.
func TestRekeyChangesThePassphraseAndTheDataKey(t *testing.T) {
	v, path := newVault(t)
	a, err := v.Add("STRIPE_KEY", []byte(secretA), 8)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.SetBinding("STRIPE_KEY", &Binding{Alias: "stripe", Scheme: "https", Host: "api.example.test", Methods: []string{"GET"}, PathPrefix: "/v1/", Header: "Authorization", HeaderScheme: "Bearer"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	oldCopy := filepath.Join(t.TempDir(), "copy.json")
	if err := os.WriteFile(oldCopy, before, 0o600); err != nil {
		t.Fatal(err)
	}
	listed := v.List()

	const newPass = "another passphrase FAKE"
	if err := v.Rekey(sealer(newPass)); err != nil {
		t.Fatal(err)
	}
	// Still unlocked, and everything is as it was: names, masks, bindings, values.
	if v.Locked() || value(t, v, "STRIPE_KEY") != secretA {
		t.Fatal("after Rekey the vault is locked or the value changed")
	}
	if after := v.List(); len(after) != 1 || after[0].Mask != a.Mask || after[0].ShapeMask != a.ShapeMask || after[0].ID != a.ID ||
		after[0].Binding == nil || after[0].Binding.Host != "api.example.test" || after[0].Updated != listed[0].Updated {
		t.Fatalf("after Rekey the list changed: %+v", after)
	}
	// It still works: add, reload, unlock with the new passphrase only.
	if _, err := v.Add("DB_PASSWORD", []byte(secretB), -1); err != nil {
		t.Fatal(err)
	}
	if err := v.Check(sealer(newPass)); err != nil {
		t.Errorf("Check with the new passphrase: %v", err)
	}
	if err := v.Check(sealer(pass)); !errors.Is(err, keyseal.ErrWrongKey) {
		t.Errorf("Check with the old passphrase: %v", err)
	}
	w := reopen(t, path)
	if err := w.Unlock(sealer(pass)); !errors.Is(err, keyseal.ErrWrongKey) {
		t.Fatalf("the old passphrase after Rekey: %v", err)
	}
	if err := w.Unlock(sealer(newPass)); err != nil {
		t.Fatal(err)
	}
	if value(t, w, "STRIPE_KEY") != secretA || value(t, w, "DB_PASSWORD") != secretB {
		t.Fatal("values changed across Rekey and reload")
	}

	// Nothing of the old file's secret parts is in the new file: a new data
	// key means new ciphertexts and a new wrapped key.
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := reopen(t, oldCopy)
	for _, r := range old.f.Records {
		for _, n := range w.f.Records {
			if bytes.Equal(r.CT, n.CT) || bytes.Equal(r.Nonce, n.Nonce) {
				t.Error("a record was carried over without being encrypted again")
			}
		}
	}
	if bytes.Equal(old.f.Seal, w.f.Seal) || bytes.Equal(old.f.MAC, w.f.MAC) || old.f.VaultID != w.f.VaultID {
		t.Error("the wrapped key or the file's check did not change, or the vault's identity did")
	}
	for _, s := range []string{secretA, secretB, pass, newPass} {
		if bytes.Contains(after, []byte(s)) {
			t.Fatal("the vault file holds a value or a passphrase in clear")
		}
	}

	// The old copy with the old passphrase gives what it held then, and
	// its data key opens nothing of the new file.
	if err := old.Unlock(sealer(pass)); err != nil {
		t.Fatal(err)
	}
	if value(t, old, "STRIPE_KEY") != secretA {
		t.Fatal("the old copy no longer opens")
	}
	for i := range w.f.Records {
		if _, _, err := old.open(&w.f.Records[i]); err == nil {
			t.Error("the old data key opens a record of the new file")
		}
	}
	// A new record put into the old file's place, or an old one into the
	// new file's, is noticed.
	mixed := reopen(t, path)
	mixed.f.Records[0] = old.f.Records[0]
	if err := mixed.Unlock(sealer(newPass)); !errors.Is(err, ErrTampered) {
		t.Errorf("an old record in the new file: %v", err)
	}
}

func TestRekeyNeedsAnUnlockedVaultAndLeavesItAloneOnFailure(t *testing.T) {
	v, path := newVault(t)
	if _, err := v.Add("STRIPE_KEY", []byte(secretA), -1); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	// A sealer that fails: a chip that is gone.
	fake := tpmtest.New()
	fake.Gone = true
	gone := keyseal.NewChip([]byte(pass), func() (*tpm.Chip, error) { return tpm.New(fake), nil })
	if err := v.Rekey(gone); err == nil {
		t.Fatal("Rekey with a chip that is gone: no error")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) || v.Locked() || value(t, v, "STRIPE_KEY") != secretA || v.SealKind() != keyseal.KindPassphrase {
		t.Fatal("a failed Rekey changed the file or the open vault")
	}
	if err := v.Check(sealer(pass)); err != nil {
		t.Fatalf("after a failed Rekey the passphrase is refused: %v", err)
	}
	// The folder cannot be written: the new file cannot be put in place.
	// Not as root, whom a mode does not stop, and not on Windows, where a
	// folder's mode does not stop a file from being made in it.
	if os.Geteuid() != 0 && runtime.GOOS != "windows" {
		dir := filepath.Dir(path)
		os.Chmod(dir, 0o500)
		err := v.Rekey(sealer("another passphrase FAKE"))
		os.Chmod(dir, 0o700)
		if err == nil {
			t.Fatal("Rekey into a folder that cannot be written: no error")
		}
		if after, _ := os.ReadFile(path); !bytes.Equal(before, after) || value(t, v, "STRIPE_KEY") != secretA {
			t.Fatal("a Rekey that could not save changed the file or the open vault")
		}
		if err := v.Check(sealer(pass)); err != nil {
			t.Fatalf("after a Rekey that could not save, the passphrase is refused: %v", err)
		}
	}
	// No file is left behind by the failed tries.
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".vault-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}

	v.Lock()
	if err := v.Rekey(sealer("another passphrase FAKE")); !errors.Is(err, ErrLocked) {
		t.Errorf("Rekey on a locked vault: %v", err)
	}
}

// Bound to a chip, released again, and what each state of the file opens with.
func TestRekeyBindsToAChipAndReleases(t *testing.T) {
	v, path := newVault(t)
	if _, err := v.Add("STRIPE_KEY", []byte(secretA), -1); err != nil {
		t.Fatal(err)
	}
	if v.SealKind() != keyseal.KindPassphrase || v.HasRecovery() {
		t.Fatalf("a new vault: kind %q, recovery %v", v.SealKind(), v.HasRecovery())
	}
	fake, elsewhere := tpmtest.New(), tpmtest.New()
	on := func(f *tpmtest.Fake) func() (*tpm.Chip, error) {
		return func() (*tpm.Chip, error) { return tpm.New(f), nil }
	}
	bound := keyseal.NewChip([]byte(pass), on(fake)).WithRecoveryKey()
	if err := v.Rekey(bound); err != nil {
		t.Fatal(err)
	}
	recovery := bound.RecoveryKey()
	if v.SealKind() != keyseal.KindChip || !v.HasRecovery() || len(recovery) != keyseal.RecoveryLen {
		t.Fatalf("after binding: kind %q, recovery %v", v.SealKind(), v.HasRecovery())
	}
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, recovery) || bytes.Contains(raw, []byte(keyseal.FormatRecovery(recovery))) {
		t.Fatal("the vault file holds the recovery key")
	}

	w := reopen(t, path)
	// The passphrase alone no longer opens the file.
	if err := w.Unlock(sealer(pass)); err == nil {
		t.Fatal("the passphrase sealer opened a bound vault")
	}
	// On another machine the right passphrase opens nothing.
	if err := w.Unlock(keyseal.NewChip([]byte(pass), on(elsewhere))); !errors.Is(err, keyseal.ErrOtherChip) {
		t.Fatalf("on another chip: %v", err)
	}
	if err := w.Unlock(keyseal.NewChip([]byte("a wrong passphrase"), on(fake))); !errors.Is(err, keyseal.ErrWrongKey) {
		t.Fatalf("a wrong passphrase on the right chip: %v", err)
	}
	if !w.Locked() {
		t.Fatal("the vault is open after refused tries")
	}
	if err := w.Unlock(keyseal.NewChip([]byte(pass), on(fake))); err != nil {
		t.Fatal(err)
	}
	if value(t, w, "STRIPE_KEY") != secretA {
		t.Fatal("the value changed")
	}
	if err := w.Check(keyseal.NewChip([]byte(pass), on(fake))); err != nil {
		t.Errorf("Check on a bound vault: %v", err)
	}
	if err := w.Check(keyseal.NewChip([]byte("a wrong passphrase"), on(fake))); !errors.Is(err, keyseal.ErrWrongKey) {
		t.Errorf("Check with a wrong passphrase on a bound vault: %v", err)
	}
	// The recovery key stands in for the chip, anywhere.
	r := reopen(t, path)
	if err := r.Unlock(keyseal.NewChipRecovery([]byte(pass), recovery)); err != nil {
		t.Fatal(err)
	}
	if value(t, r, "STRIPE_KEY") != secretA {
		t.Fatal("the value changed")
	}
	// From there the vault is bound to the new machine's chip; the old
	// recovery key is then worth nothing.
	again := keyseal.NewChip([]byte(pass), on(elsewhere)).WithRecoveryKey()
	if err := r.Rekey(again); err != nil {
		t.Fatal(err)
	}
	moved := reopen(t, path)
	if err := moved.Unlock(keyseal.NewChipRecovery([]byte(pass), recovery)); !errors.Is(err, keyseal.ErrWrongRecovery) {
		t.Errorf("the old recovery key after binding anew: %v", err)
	}
	if err := moved.Unlock(keyseal.NewChip([]byte(pass), on(fake))); !errors.Is(err, keyseal.ErrOtherChip) {
		t.Errorf("the old chip after binding anew: %v", err)
	}
	if err := moved.Unlock(keyseal.NewChip([]byte(pass), on(elsewhere))); err != nil {
		t.Fatal(err)
	}
	// Released: the passphrase alone opens it again, and no chip is asked.
	if err := moved.Rekey(sealer(pass)); err != nil {
		t.Fatal(err)
	}
	if moved.SealKind() != keyseal.KindPassphrase || moved.HasRecovery() {
		t.Fatalf("after releasing: kind %q", moved.SealKind())
	}
	plain := reopen(t, path)
	if err := plain.Unlock(sealer(pass)); err != nil {
		t.Fatal(err)
	}
	if value(t, plain, "STRIPE_KEY") != secretA {
		t.Fatal("the value changed")
	}
	if fake.Loaded() != 0 || elsewhere.Loaded() != 0 {
		t.Error("objects were left loaded in a chip")
	}
}
