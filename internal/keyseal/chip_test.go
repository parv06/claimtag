package keyseal

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"claimtag/internal/tpm"
	"claimtag/internal/tpm/tpmtest"
)

const chipPass = "correct horse FAKE"

func onFake(f *tpmtest.Fake) func() (*tpm.Chip, error) {
	return func() (*tpm.Chip, error) { return tpm.New(f), nil }
}

// sealedForChip seals testKey for the chip behind open and returns the key
// record and the recovery key.
func sealedForChip(t *testing.T, open func() (*tpm.Chip, error)) (record, recovery []byte) {
	t.Helper()
	c := NewChip([]byte(chipPass), open).WithRecoveryKey()
	w, err := c.Seal(testKey, []byte("vault-1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.RecoveryKey()) != RecoveryLen {
		t.Fatalf("a recovery key of %d bytes", len(c.RecoveryKey()))
	}
	return w, c.RecoveryKey()
}

// chipSealerBehaves is run against the stand-in and against a software chip.
func chipSealerBehaves(t *testing.T, open, openOther func() (*tpm.Chip, error)) {
	w, recovery := sealedForChip(t, open)
	ctx := []byte("vault-1")
	dst := func() []byte { return make([]byte, 0, 64) }

	for _, secret := range [][]byte{testKey, []byte(chipPass), recovery} {
		if bytes.Contains(w, secret) {
			t.Fatal("the key record holds a key, the passphrase or the recovery key in clear")
		}
	}
	if !HasRecovery(w) {
		t.Error("HasRecovery says no")
	}

	// The passphrase and the chip.
	got, err := NewChip([]byte(chipPass), open).Unseal(w, ctx, dst())
	if err != nil || !bytes.Equal(got, testKey) {
		t.Fatalf("with the passphrase and the chip: %v", err)
	}
	// The passphrase and the recovery key, with no chip at all.
	got, err = NewChipRecovery([]byte(chipPass), recovery).Unseal(w, ctx, dst())
	if err != nil || !bytes.Equal(got, testKey) {
		t.Fatalf("with the passphrase and the recovery key: %v", err)
	}

	// Each of the two alone is not enough, and neither is a wrong one.
	if _, err := NewChip([]byte("a wrong passphrase"), open).Unseal(w, ctx, dst()); !errors.Is(err, ErrWrongKey) || errors.Is(err, ErrWrongRecovery) {
		t.Errorf("a wrong passphrase with the chip: %v", err)
	}
	if _, err := NewChipRecovery([]byte("a wrong passphrase"), recovery).Unseal(w, ctx, dst()); !errors.Is(err, ErrWrongRecovery) || !errors.Is(err, ErrWrongKey) {
		t.Errorf("a wrong passphrase with the recovery key: %v", err)
	}
	other := append([]byte(nil), recovery...)
	other[0] ^= 1
	if _, err := NewChipRecovery([]byte(chipPass), other).Unseal(w, ctx, dst()); !errors.Is(err, ErrWrongRecovery) {
		t.Errorf("a wrong recovery key: %v", err)
	}
	if _, err := NewChip([]byte(chipPass), nil).Unseal(w, ctx, dst()); !errors.Is(err, ErrNoChip) {
		t.Errorf("no chip: %v", err)
	}
	if _, err := NewChip([]byte(chipPass), func() (*tpm.Chip, error) { return nil, errors.New("it is missing") }).Unseal(w, ctx, dst()); !errors.Is(err, ErrNoChip) || !strings.Contains(err.Error(), "it is missing") {
		t.Errorf("a chip that cannot be reached: %v", err)
	}
	// The file on another machine: the right passphrase opens nothing.
	if _, err := NewChip([]byte(chipPass), openOther).Unseal(w, ctx, dst()); !errors.Is(err, ErrOtherChip) {
		t.Errorf("the right passphrase on another chip: %v", err)
	}
	// Another vault's context.
	if _, err := NewChip([]byte(chipPass), open).Unseal(w, []byte("vault-2"), dst()); !errors.Is(err, ErrWrongKey) {
		t.Errorf("another vault's context: %v", err)
	}
	if _, err := NewChipRecovery([]byte(chipPass), recovery).Unseal(w, []byte("vault-2"), dst()); !errors.Is(err, ErrWrongKey) {
		t.Errorf("another vault's context, with the recovery key: %v", err)
	}

	// A key record that was changed in the file.
	mutate := func(f func(*chipBlob)) []byte {
		var b chipBlob
		if err := json.Unmarshal(w, &b); err != nil {
			t.Fatal(err)
		}
		f(&b)
		out, _ := json.Marshal(&b)
		return out
	}
	for name, changed := range map[string][]byte{
		"the two slots swapped":               mutate(func(b *chipBlob) { b.Chip, *b.Recovery = *b.Recovery, b.Chip }),
		"another salt":                        mutate(func(b *chipBlob) { b.Salt[0] ^= 1 }),
		"a changed wrapped key":               mutate(func(b *chipBlob) { b.Chip.Wrapped[0] ^= 1; b.Recovery.Wrapped[0] ^= 1 }),
		"a changed nonce":                     mutate(func(b *chipBlob) { b.Chip.Nonce[0] ^= 1; b.Recovery.Nonce[0] ^= 1 }),
		"a changed public part":               mutate(func(b *chipBlob) { b.Public[len(b.Public)-1] ^= 1 }),
		"a changed private part":              mutate(func(b *chipBlob) { b.Private[len(b.Private)-1] ^= 1 }),
		"weaker parameters":                   mutate(func(b *chipBlob) { b.MemoryKiB = minMemoryKiB }),
		"parameters below the minimum":        mutate(func(b *chipBlob) { b.MemoryKiB = 8 }),
		"parameters that take all memory":     mutate(func(b *chipBlob) { b.MemoryKiB = 1 << 31 }),
		"a parent this version does not know": mutate(func(b *chipBlob) { b.Parent = "owner-rsa-2048-v9" }),
		"no sealed object":                    mutate(func(b *chipBlob) { b.Public, b.Private = nil, nil }),
		"a short nonce":                       mutate(func(b *chipBlob) { b.Chip.Nonce = b.Chip.Nonce[:4]; b.Recovery.Nonce = nil }),
		"not a record at all":                 []byte("{"),
	} {
		if key, err := NewChip([]byte(chipPass), open).Unseal(changed, ctx, dst()); err == nil {
			t.Errorf("%s: opened with the chip, key %x", name, key)
		}
		if key, err := NewChipRecovery([]byte(chipPass), recovery).Unseal(changed, ctx, dst()); err == nil {
			t.Errorf("%s: opened with the recovery key, key %x", name, key)
		}
	}

	// Without a recovery key there is no second way in.
	plain, err := NewChip([]byte(chipPass), open).Seal(testKey, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if HasRecovery(plain) {
		t.Error("a record made without a recovery key says it has one")
	}
	if _, err := NewChipRecovery([]byte(chipPass), recovery).Unseal(plain, ctx, dst()); !errors.Is(err, ErrNoRecovery) {
		t.Errorf("a recovery key for a record that has none: %v", err)
	}
	if got, err := NewChip([]byte(chipPass), open).Unseal(plain, ctx, dst()); err != nil || !bytes.Equal(got, testKey) {
		t.Errorf("a record without a recovery key, with the chip: %v", err)
	}
	// Two records for the same key share nothing.
	w2, recovery2 := sealedForChip(t, open)
	if bytes.Equal(w, w2) || bytes.Equal(recovery, recovery2) {
		t.Error("two seals gave the same record or the same recovery key")
	}
	// A sealer made for recovery cannot seal.
	if _, err := NewChipRecovery([]byte(chipPass), recovery).Seal(testKey, ctx); err == nil {
		t.Error("a recovery sealer sealed")
	}
	// The passphrase sealer does not read this kind of record, nor this one that.
	if _, err := NewPassphrase([]byte(chipPass)).Unseal(w, ctx, dst()); err == nil {
		t.Error("the passphrase sealer opened a chip record")
	}
	if _, err := NewChip([]byte(chipPass), open).Unseal(seal(t, chipPass, "vault-1"), ctx, dst()); err == nil {
		t.Error("the chip sealer opened a passphrase record")
	}
}

func TestChipSealer(t *testing.T) {
	fake, other := tpmtest.New(), tpmtest.New()
	chipSealerBehaves(t, onFake(fake), onFake(other))
	if fake.Loaded() != 0 || other.Loaded() != 0 {
		t.Errorf("objects were left loaded: %d and %d", fake.Loaded(), other.Loaded())
	}

	// The chip is asked once per try, and every connection is closed.
	fake = tpmtest.New()
	opened := 0
	open := func() (*tpm.Chip, error) { opened++; return tpm.New(fake), nil }
	w, recovery := sealedForChip(t, open)
	NewChip([]byte(chipPass), open).Unseal(w, []byte("vault-1"), make([]byte, 0, 64))
	NewChip([]byte("a wrong passphrase"), open).Unseal(w, []byte("vault-1"), make([]byte, 0, 64))
	if opened != 3 || fake.Closed != 3 || fake.Wrong != 1 {
		t.Errorf("the chip was opened %d times and closed %d times, with %d refused authorization(s)", opened, fake.Closed, fake.Wrong)
	}
	// The recovery key never asks a chip.
	NewChipRecovery([]byte(chipPass), recovery).Unseal(w, []byte("vault-1"), make([]byte, 0, 64))
	if opened != 3 {
		t.Error("an unlock with the recovery key asked the chip")
	}

	// The chip after a reset is another chip; the recovery key still works.
	fake.Reset()
	if _, err := NewChip([]byte(chipPass), open).Unseal(w, []byte("vault-1"), make([]byte, 0, 64)); !errors.Is(err, ErrOtherChip) {
		t.Errorf("the chip after a reset: %v", err)
	}
	if got, err := NewChipRecovery([]byte(chipPass), recovery).Unseal(w, []byte("vault-1"), make([]byte, 0, 64)); err != nil || !bytes.Equal(got, testKey) {
		t.Errorf("the recovery key after the chip was reset: %v", err)
	}
	// A chip that stops answering in the middle.
	fake.Gone = true
	if _, err := NewChip([]byte(chipPass), open).Unseal(w, []byte("vault-1"), make([]byte, 0, 64)); !errors.Is(err, ErrNoChip) {
		t.Errorf("a chip that is gone: %v", err)
	}
	if _, err := NewChip([]byte(chipPass), open).Seal(testKey, []byte("vault-1")); err == nil {
		t.Error("sealed with a chip that is gone")
	}
}

func TestChipSealerAgainstASoftwareChip(t *testing.T) {
	first, second := tpmtest.Swtpm(t), tpmtest.Swtpm(t)
	chipSealerBehaves(t,
		func() (*tpm.Chip, error) { return tpm.Open(first) },
		func() (*tpm.Chip, error) { return tpm.Open(second) })
}

func TestRecoveryKeyAsText(t *testing.T) {
	key := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 250, 251, 252, 253, 254, 255, 16, 32, 64, 128}
	text := string(FormatRecovery(key))
	if len(text) != 44 || strings.Count(text, "-") != 8 || strings.ContainsAny(text, "ILOUabcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("the key as text: %q", text)
	}
	for _, typed := range []string{text, strings.ToLower(text), strings.ReplaceAll(text, "-", ""), strings.ReplaceAll(text, "-", " "), "  " + text + "\n",
		strings.NewReplacer("0", "O", "1", "l").Replace(text), strings.NewReplacer("0", "o", "1", "I").Replace(text)} {
		got, err := ParseRecovery([]byte(typed))
		if err != nil || !bytes.Equal(got, key) {
			t.Errorf("%q: %x, %v", typed, got, err)
		}
	}
	// Every single wrong character is caught, wherever it is.
	plain := strings.ReplaceAll(text, "-", "")
	missed := 0
	for i := range plain {
		for _, c := range recoveryAlphabet {
			if byte(c) == plain[i] {
				continue
			}
			if _, err := ParseRecovery([]byte(plain[:i] + string(c) + plain[i+1:])); err == nil {
				missed++
			}
		}
	}
	// 20 check bits: of the 1116 single mistakes, about one in a million
	// would slip through by chance.
	if missed != 0 {
		t.Errorf("%d single typing mistakes were not caught", missed)
	}
	// Two characters swapped.
	for i := 0; i+1 < len(plain); i++ {
		if plain[i] == plain[i+1] {
			continue
		}
		swapped := plain[:i] + string(plain[i+1]) + string(plain[i]) + plain[i+2:]
		if _, err := ParseRecovery([]byte(swapped)); err == nil {
			t.Errorf("two swapped characters at %d were not caught", i)
		}
	}
	for _, bad := range []string{"", "0000", plain[:35], plain + "0", strings.Replace(plain, plain[:1], "U", 1), strings.Replace(plain, plain[:1], "!", 1), strings.Replace(plain, plain[:1], "é", 1)} {
		if _, err := ParseRecovery([]byte(bad)); !errors.Is(err, ErrRecoveryTyped) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// Different keys read differently, and all of them come back.
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		k := make([]byte, RecoveryLen)
		k[i%RecoveryLen] = byte(i)
		k[(i*7)%RecoveryLen] ^= byte(i >> 3)
		s := string(FormatRecovery(k))
		if got, err := ParseRecovery([]byte(s)); err != nil || !bytes.Equal(got, k) {
			t.Fatalf("%x: %v", k, err)
		}
		seen[s] = true
	}
	if len(seen) < 400 {
		t.Errorf("only %d different texts for 500 keys", len(seen))
	}
}

// A recovery key that the caller made is the one the record opens with, it
// is not handed back, and the sealer does not keep or wipe what is not its
// own.
func TestSealWithARecoveryKeyThatTheCallerMade(t *testing.T) {
	fake := tpmtest.New()
	ctx := []byte("vault-1")
	key, err := NewRecoveryKey()
	if err != nil || len(key) != RecoveryLen {
		t.Fatalf("a new key: %d bytes, %v", len(key), err)
	}
	other, _ := NewRecoveryKey()
	if bytes.Equal(key, other) || bytes.Equal(key, make([]byte, RecoveryLen)) {
		t.Fatal("two new keys are equal, or a key is all zeros")
	}
	kept := append([]byte(nil), key...)
	c := NewChip([]byte(chipPass), onFake(fake)).WithRecovery(key)
	w, err := c.Seal(testKey, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.RecoveryKey() != nil {
		t.Error("a key that the caller made was handed back as a new one")
	}
	if !bytes.Equal(key, kept) {
		t.Error("the caller's key was changed")
	}
	if !HasRecovery(w) || bytes.Contains(w, key) {
		t.Fatal("the record has no recovery slot, or holds the key in clear")
	}
	dst := make([]byte, 0, 64)
	if got, err := NewChipRecovery([]byte(chipPass), key).Unseal(w, ctx, dst); err != nil || !bytes.Equal(got, testKey) {
		t.Fatalf("with the caller's key: %v", err)
	}
	if _, err := NewChipRecovery([]byte(chipPass), other).Unseal(w, ctx, dst); !errors.Is(err, ErrWrongRecovery) {
		t.Fatalf("with another key: %v", err)
	}
	if err := c.Verify(w, ctx, testKey); err != nil {
		t.Fatalf("Verify of a good record: %v", err)
	}
	// A key of another length is refused.
	for _, n := range []int{1, RecoveryLen - 1, RecoveryLen + 1, 64} {
		if _, err := NewChip([]byte(chipPass), onFake(fake)).WithRecovery(make([]byte, n)).Seal(testKey, ctx); err == nil {
			t.Errorf("a recovery key of %d bytes was accepted", n)
		}
	}
	if w, err := NewChip([]byte(chipPass), onFake(fake)).WithRecovery(nil).Seal(testKey, ctx); err != nil || HasRecovery(w) {
		t.Errorf("without a key: recovery slot %v, %v", HasRecovery(w), err)
	}
	if fake.Loaded() != 0 {
		t.Error("objects were left loaded in the chip")
	}
}

// Verify opens what Seal made, by both ways, and says so when either does
// not give back the key that was sealed.
func TestVerify(t *testing.T) {
	fake, otherChip := tpmtest.New(), tpmtest.New()
	ctx := []byte("vault-1")
	for _, withKey := range []bool{false, true} {
		c := NewChip([]byte(chipPass), onFake(fake))
		if withKey {
			c.WithRecoveryKey()
		}
		w, err := c.Seal(testKey, ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Verify(w, ctx, testKey); err != nil {
			t.Fatalf("recovery key %v: a good record: %v", withKey, err)
		}
		wrongKey := append([]byte(nil), testKey...)
		wrongKey[0] ^= 1
		if err := c.Verify(w, ctx, wrongKey); err == nil || !strings.Contains(err.Error(), "another key") {
			t.Errorf("recovery key %v: a record that opens to another key: %v", withKey, err)
		}
		if err := c.Verify(w, []byte("vault-2"), testKey); err == nil {
			t.Errorf("recovery key %v: a record for another vault passed", withKey)
		}
		// The chip is another one when the record is opened.
		late := NewChip([]byte(chipPass), onFake(otherChip))
		late.issued, late.given = c.issued, c.given
		if err := late.Verify(w, ctx, testKey); err == nil || !strings.Contains(err.Error(), "does not open with the chip") {
			t.Errorf("recovery key %v: opened by another chip: %v", withKey, err)
		}
		if !withKey {
			continue
		}
		// The recovery slot is damaged: the chip's way still works, and
		// Verify must notice the other one.
		var b chipBlob
		if err := json.Unmarshal(w, &b); err != nil {
			t.Fatal(err)
		}
		b.Recovery.Wrapped[0] ^= 1
		damaged, _ := json.Marshal(&b)
		if _, err := NewChip([]byte(chipPass), onFake(fake)).Unseal(damaged, ctx, make([]byte, 0, 64)); err != nil {
			t.Fatalf("the chip's way on a record with a damaged recovery slot: %v", err)
		}
		if err := c.Verify(damaged, ctx, testKey); err == nil || !strings.Contains(err.Error(), "recovery key") {
			t.Errorf("a damaged recovery slot: %v", err)
		}
	}
	if fake.Loaded() != 0 || otherChip.Loaded() != 0 {
		t.Error("objects were left loaded in a chip")
	}
}
