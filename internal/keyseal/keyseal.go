// Package keyseal wraps the vault's data key.
//
// The vault never stores its data key in clear. It hands the key to a Sealer
// and stores what comes back. Version 1 has one Sealer, which derives a
// wrapping key from a passphrase. A Sealer bound to a TPM chip can be added
// later without changing the vault.
//
// The exact construction is written in docs/CRYPTO.md.
package keyseal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

// Sealer wraps and unwraps a data key.
type Sealer interface {
	// Kind names the method, and is stored in the vault file.
	Kind() string
	// Seal wraps dataKey. context is authenticated with it, so that a wrapped
	// key cannot be moved to another vault.
	Seal(dataKey, context []byte) (wrapped []byte, err error)
	// Unseal unwraps into dst (which must have room for the key) and returns
	// the key. It returns ErrWrongKey when the passphrase, the chip or the
	// context does not match.
	Unseal(wrapped, context, dst []byte) (dataKey []byte, err error)
}

// ErrWrongKey means the wrapped key did not open.
var ErrWrongKey = errors.New("wrong passphrase, or the vault file was changed")

// KindPassphrase is the Kind of the passphrase sealer.
const KindPassphrase = "passphrase-argon2id"

// Argon2id parameters for new vaults: the second recommended option of
// RFC 9106 (section 4), for machines where 2 GiB per unlock is too much.
const (
	DefaultTime      = 3
	DefaultMemoryKiB = 64 * 1024
	DefaultThreads   = 4
	saltLen          = 16
	keyLen           = 32
)

// Bounds on parameters read from a vault file. Below the minimum the file is
// refused as too weak; above the maximum it is refused so that a tampered file
// cannot make an unlock take all memory.
const (
	minMemoryKiB = 19 * 1024
	maxMemoryKiB = 4 * 1024 * 1024
	minTime      = 1
	maxTime      = 64
	maxThreads   = 64
)

type passphraseBlob struct {
	Salt      []byte `json:"salt"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	Nonce     []byte `json:"nonce"`
	Wrapped   []byte `json:"wrapped"`
}

// Passphrase is a Sealer that derives the wrapping key with Argon2id and
// wraps with AES-256-GCM.
type Passphrase struct {
	pass []byte
}

// NewPassphrase returns a sealer for the given passphrase. The sealer keeps
// the slice it is given; the caller wipes it when the sealer is no longer needed.
func NewPassphrase(pass []byte) *Passphrase { return &Passphrase{pass: pass} }

// Kind implements Sealer.
func (p *Passphrase) Kind() string { return KindPassphrase }

func (p *Passphrase) gcm(b *passphraseBlob) (cipher.AEAD, func(), error) {
	kek := argon2.IDKey(p.pass, b.Salt, b.Time, b.MemoryKiB, b.Threads, keyLen)
	wipe := func() { clear(kek) }
	block, err := aes.NewCipher(kek)
	if err != nil {
		wipe()
		return nil, nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		wipe()
		return nil, nil, err
	}
	return aead, wipe, nil
}

// Seal implements Sealer.
func (p *Passphrase) Seal(dataKey, context []byte) ([]byte, error) {
	b := passphraseBlob{Time: DefaultTime, MemoryKiB: DefaultMemoryKiB, Threads: DefaultThreads,
		Salt: make([]byte, saltLen)}
	if _, err := rand.Read(b.Salt); err != nil {
		return nil, err
	}
	aead, wipe, err := p.gcm(&b)
	if err != nil {
		return nil, err
	}
	defer wipe()
	b.Nonce = make([]byte, aead.NonceSize())
	if _, err := rand.Read(b.Nonce); err != nil {
		return nil, err
	}
	b.Wrapped = aead.Seal(nil, b.Nonce, dataKey, sealContext(&b, context))
	return json.Marshal(&b)
}

// Unseal implements Sealer.
func (p *Passphrase) Unseal(wrapped, context, dst []byte) ([]byte, error) {
	var b passphraseBlob
	if err := json.Unmarshal(wrapped, &b); err != nil {
		return nil, fmt.Errorf("the vault's key record is damaged: %w", err)
	}
	if b.MemoryKiB < minMemoryKiB || b.MemoryKiB > maxMemoryKiB || b.Time < minTime || b.Time > maxTime ||
		b.Threads < 1 || b.Threads > maxThreads || len(b.Salt) != saltLen {
		return nil, errors.New("the vault's key record has parameters outside the accepted range")
	}
	aead, wipe, err := p.gcm(&b)
	if err != nil {
		return nil, err
	}
	defer wipe()
	if len(b.Nonce) != aead.NonceSize() {
		return nil, errors.New("the vault's key record is damaged")
	}
	key, err := aead.Open(dst[:0], b.Nonce, b.Wrapped, sealContext(&b, context))
	if err != nil {
		return nil, ErrWrongKey
	}
	return key, nil
}

// sealContext binds the wrapped key to the vault and to the parameters it was
// derived with, so that neither can be swapped in the file.
func sealContext(b *passphraseBlob, context []byte) []byte {
	out := []byte("claimtag keyseal v1 " + KindPassphrase + "\x00")
	out = append(out, byte(b.Time>>24), byte(b.Time>>16), byte(b.Time>>8), byte(b.Time))
	out = append(out, byte(b.MemoryKiB>>24), byte(b.MemoryKiB>>16), byte(b.MemoryKiB>>8), byte(b.MemoryKiB))
	out = append(out, b.Threads)
	out = append(out, b.Salt...)
	return append(out, context...)
}
