package keyseal

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

var testKey = bytes.Repeat([]byte{0x42}, 32)

func seal(t *testing.T, pass, ctx string) []byte {
	t.Helper()
	w, err := NewPassphrase([]byte(pass)).Seal(testKey, []byte(ctx))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestRoundTrip(t *testing.T) {
	w := seal(t, "correct horse FAKE", "vault-1")
	dst := make([]byte, 0, 64)
	got, err := NewPassphrase([]byte("correct horse FAKE")).Unseal(w, []byte("vault-1"), dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, testKey) {
		t.Fatal("key changed in the round trip")
	}
	if bytes.Contains(w, testKey) {
		t.Fatal("the wrapped blob contains the key in clear")
	}
}

func TestWrongPassphraseAndWrongContext(t *testing.T) {
	w := seal(t, "correct horse FAKE", "vault-1")
	if _, err := NewPassphrase([]byte("wrong")).Unseal(w, []byte("vault-1"), make([]byte, 64)); !errors.Is(err, ErrWrongKey) {
		t.Errorf("wrong passphrase: %v", err)
	}
	if _, err := NewPassphrase([]byte("correct horse FAKE")).Unseal(w, []byte("vault-2"), make([]byte, 64)); !errors.Is(err, ErrWrongKey) {
		t.Errorf("wrong context: %v", err)
	}
}

func TestTwoSealsDiffer(t *testing.T) {
	if bytes.Equal(seal(t, "p-FAKE-p-FAKE", "c"), seal(t, "p-FAKE-p-FAKE", "c")) {
		t.Fatal("two seals of the same key are identical: salt or nonce is not random")
	}
}

func TestTamperedParametersAreRefused(t *testing.T) {
	w := seal(t, "correct horse FAKE", "vault-1")
	mutate := func(f func(*passphraseBlob)) []byte {
		var b passphraseBlob
		if err := json.Unmarshal(w, &b); err != nil {
			t.Fatal(err)
		}
		f(&b)
		out, _ := json.Marshal(&b)
		return out
	}
	cases := map[string][]byte{
		"weaker memory":   mutate(func(b *passphraseBlob) { b.MemoryKiB = 8 }),
		"huge memory":     mutate(func(b *passphraseBlob) { b.MemoryKiB = 1 << 31 }),
		"zero time":       mutate(func(b *passphraseBlob) { b.Time = 0 }),
		"other valid mem": mutate(func(b *passphraseBlob) { b.MemoryKiB = 32 * 1024 }),
		"flipped salt":    mutate(func(b *passphraseBlob) { b.Salt[0] ^= 1 }),
		"flipped nonce":   mutate(func(b *passphraseBlob) { b.Nonce[0] ^= 1 }),
		"flipped wrapped": mutate(func(b *passphraseBlob) { b.Wrapped[0] ^= 1 }),
		"not json":        []byte("{"),
	}
	for name, blob := range cases {
		if _, err := NewPassphrase([]byte("correct horse FAKE")).Unseal(blob, []byte("vault-1"), make([]byte, 64)); err == nil {
			t.Errorf("%s: unseal succeeded", name)
		}
	}
}
