package keyseal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"claimtag/internal/tpm"
)

// KindChip is the Kind of the sealer that needs the passphrase and, with
// it, either this machine's security chip or the recovery key.
const KindChip = "tpm2+passphrase-argon2id"

var (
	// ErrNoChip means the vault is bound to a security chip and no chip
	// could be asked. The reason is wrapped.
	ErrNoChip = errors.New("this vault is bound to the security chip of the machine it was made on")
	// ErrOtherChip means a chip was asked and it is not the one the vault
	// is bound to.
	ErrOtherChip = errors.New("this vault is bound to another security chip, or the chip was reset since")
	// ErrWrongRecovery is ErrWrongKey for an unlock with the recovery key.
	ErrWrongRecovery = fmt.Errorf("wrong passphrase or recovery key: %w", ErrWrongKey)
	// ErrNoRecovery means the vault was bound without a recovery key.
	ErrNoRecovery = errors.New("this vault has no recovery key")
)

// Labels that keep the keys derived from one passphrase apart.
const (
	infoChipAuth     = "claimtag keyseal v1 chip authorization"
	infoChipWrap     = "claimtag keyseal v1 chip wrapping key"
	infoRecoveryWrap = "claimtag keyseal v1 recovery wrapping key"
)

const (
	machineSecretLen = 32
	// RecoveryLen is the length of a recovery key in bytes: 160 random bits.
	RecoveryLen = 20
)

type slot struct {
	Nonce   []byte `json:"nonce"`
	Wrapped []byte `json:"wrapped"`
}

type chipBlob struct {
	Salt      []byte `json:"salt"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	// The sealed object that holds the machine secret, and the parent key
	// of the chip that it was made under. Neither part is secret.
	Parent  string `json:"parent"`
	Public  []byte `json:"public"`
	Private []byte `json:"private"`
	// The data key, wrapped once for the chip and, when a recovery key was
	// made, once for that.
	Chip     slot  `json:"chip"`
	Recovery *slot `json:"recovery,omitempty"`
}

// Chip is a Sealer for a vault that is bound to a security chip.
//
// Two things open such a vault: the passphrase, and with it either the
// machine secret that only the chip gives out, or the recovery key. A copy
// of the vault file is of no use on another machine, whatever passphrase is
// tried, without the recovery key.
type Chip struct {
	pass     []byte
	open     func() (*tpm.Chip, error)
	recovery []byte // set: open with the recovery key, and never ask a chip
	issue    bool
	issued   []byte // the recovery key that Seal made
	given    []byte // the recovery key that the caller made
}

// NewChip returns a sealer that uses the chip that open connects to. It
// keeps pass; the caller wipes it when the sealer is no longer needed.
func NewChip(pass []byte, open func() (*tpm.Chip, error)) *Chip {
	return &Chip{pass: pass, open: open}
}

// NewChipRecovery returns a sealer that opens a bound vault with the
// recovery key in place of the chip. It cannot seal.
func NewChipRecovery(pass, recovery []byte) *Chip {
	return &Chip{pass: pass, recovery: recovery}
}

// WithRecoveryKey makes the next Seal create a recovery key as well.
func (c *Chip) WithRecoveryKey() *Chip {
	c.issue = true
	return c
}

// NewRecoveryKey makes a recovery key.
func NewRecoveryKey() ([]byte, error) {
	key := make([]byte, RecoveryLen)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}

// WithRecovery makes Seal add a second way to open the vault, with a
// recovery key that the caller made. The owner can then be shown the key
// before the vault is changed: a key that is made here and handed out
// afterwards is lost when the answer does not arrive. The caller keeps the
// key and wipes it.
func (c *Chip) WithRecovery(key []byte) *Chip {
	c.given = key
	return c
}

// Verify opens what Seal has just made, through the chip and, where there
// is one, with the recovery key, and compares each result with the key that
// was sealed. A vault must never be handed to a seal that does not open.
func (c *Chip) Verify(wrapped, context, dataKey []byte) error {
	buf := make([]byte, 0, 64)
	defer func() { clear(buf[:cap(buf)]) }()
	got, err := c.Unseal(wrapped, context, buf)
	if err != nil {
		return fmt.Errorf("the new seal does not open with the chip: %w", err)
	}
	if subtle.ConstantTimeCompare(got, dataKey) != 1 {
		return errors.New("the new seal opens to another key")
	}
	key := c.given
	if key == nil {
		key = c.issued
	}
	if key == nil {
		return nil
	}
	got, err = NewChipRecovery(c.pass, key).Unseal(wrapped, context, buf[:0])
	if err != nil {
		return fmt.Errorf("the new seal does not open with the recovery key: %w", err)
	}
	if subtle.ConstantTimeCompare(got, dataKey) != 1 {
		return errors.New("the recovery key opens the new seal to another key")
	}
	return nil
}

// RecoveryKey returns the key that the last Seal created, or nil. It is
// shown to the owner once and kept nowhere.
func (c *Chip) RecoveryKey() []byte { return c.issued }

// Kind implements Sealer.
func (c *Chip) Kind() string { return KindChip }

func gcmFor(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// wrapKey derives the key that wraps the data key in one slot: from the
// passphrase's key and from the second secret, the chip's or the recovery
// key. Who lacks either cannot derive it.
func wrapKey(passKey, second []byte, info string) (cipher.AEAD, error) {
	both := make([]byte, 0, len(passKey)+len(second))
	both = append(append(both, passKey...), second...)
	key, err := hkdf.Key(sha256.New, both, nil, info, keyLen)
	clear(both)
	if err != nil {
		return nil, err
	}
	aead, err := gcmFor(key)
	clear(key)
	return aead, err
}

func chipAuth(passKey []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, passKey, nil, infoChipAuth, tpm.MaxAuth)
}

// chipContext binds a wrapped key to its slot, to the parameters, to the
// sealed object and to the vault, so that none of them can be swapped.
func chipContext(b *chipBlob, slotName string, context []byte) []byte {
	out := []byte("claimtag keyseal v1 " + KindChip + "\x00")
	for _, p := range [][]byte{[]byte(slotName), b.Salt, []byte(b.Parent), b.Public, b.Private, context} {
		out = binary.BigEndian.AppendUint64(out, uint64(len(p)))
		out = append(out, p...)
	}
	out = binary.BigEndian.AppendUint32(out, b.Time)
	out = binary.BigEndian.AppendUint32(out, b.MemoryKiB)
	return append(out, b.Threads)
}

func (c *Chip) ask() (*tpm.Chip, error) {
	if c.open == nil {
		return nil, fmt.Errorf("%w, and no chip was asked", ErrNoChip)
	}
	chip, err := c.open()
	if err != nil {
		return nil, fmt.Errorf("%w, and that chip cannot be reached: %v", ErrNoChip, err)
	}
	return chip, nil
}

// Seal implements Sealer.
func (c *Chip) Seal(dataKey, context []byte) ([]byte, error) {
	if c.recovery != nil {
		return nil, errors.New("a vault cannot be sealed with a recovery key")
	}
	if c.given != nil && len(c.given) != RecoveryLen {
		return nil, fmt.Errorf("a recovery key has %d bytes", RecoveryLen)
	}
	c.issued = nil
	b := chipBlob{Time: DefaultTime, MemoryKiB: DefaultMemoryKiB, Threads: DefaultThreads,
		Salt: make([]byte, saltLen), Parent: tpm.ParentV1}
	if _, err := rand.Read(b.Salt); err != nil {
		return nil, err
	}
	passKey := argon2.IDKey(c.pass, b.Salt, b.Time, b.MemoryKiB, b.Threads, keyLen)
	defer clear(passKey)
	auth, err := chipAuth(passKey)
	if err != nil {
		return nil, err
	}
	defer clear(auth)
	machine := make([]byte, machineSecretLen)
	defer clear(machine)
	if _, err := rand.Read(machine); err != nil {
		return nil, err
	}
	chip, err := c.ask()
	if err != nil {
		return nil, err
	}
	b.Public, b.Private, err = chip.Seal(machine, auth)
	chip.Close()
	if err != nil {
		return nil, err
	}
	wrap := func(second []byte, info, name string) (slot, error) {
		aead, err := wrapKey(passKey, second, info)
		if err != nil {
			return slot{}, err
		}
		s := slot{Nonce: make([]byte, aead.NonceSize())}
		if _, err := rand.Read(s.Nonce); err != nil {
			return slot{}, err
		}
		s.Wrapped = aead.Seal(nil, s.Nonce, dataKey, chipContext(&b, name, context))
		return s, nil
	}
	if b.Chip, err = wrap(machine, infoChipWrap, "chip"); err != nil {
		return nil, err
	}
	if c.issue || c.given != nil {
		recovery := c.given
		if recovery == nil {
			recovery = make([]byte, RecoveryLen)
			if _, err := rand.Read(recovery); err != nil {
				return nil, err
			}
		}
		s, err := wrap(recovery, infoRecoveryWrap, "recovery")
		if err != nil {
			if c.given == nil {
				clear(recovery)
			}
			return nil, err
		}
		b.Recovery = &s
		if c.given == nil {
			c.issued = recovery
		}
	}
	out, err := json.Marshal(&b)
	if err != nil {
		return nil, err
	}
	// What Unseal would refuse to read must not be written.
	if _, err := parseChip(out); err != nil {
		return nil, fmt.Errorf("the chip gave back a sealed object that cannot be stored: %w", err)
	}
	return out, nil
}

func parseChip(wrapped []byte) (*chipBlob, error) {
	var b chipBlob
	if err := json.Unmarshal(wrapped, &b); err != nil {
		return nil, fmt.Errorf("the vault's key record is damaged: %w", err)
	}
	if b.MemoryKiB < minMemoryKiB || b.MemoryKiB > maxMemoryKiB || b.Time < minTime || b.Time > maxTime ||
		b.Threads < 1 || b.Threads > maxThreads || len(b.Salt) != saltLen {
		return nil, errors.New("the vault's key record has parameters outside the accepted range")
	}
	if len(b.Public) == 0 || len(b.Private) == 0 || len(b.Public) > 1024 || len(b.Private) > 1024 {
		return nil, errors.New("the vault's key record is damaged")
	}
	return &b, nil
}

// Unseal implements Sealer.
func (c *Chip) Unseal(wrapped, context, dst []byte) ([]byte, error) {
	b, err := parseChip(wrapped)
	if err != nil {
		return nil, err
	}
	if c.recovery != nil && b.Recovery == nil {
		return nil, ErrNoRecovery
	}
	passKey := argon2.IDKey(c.pass, b.Salt, b.Time, b.MemoryKiB, b.Threads, keyLen)
	defer clear(passKey)

	open := func(s *slot, second []byte, info, name string, wrong error) ([]byte, error) {
		aead, err := wrapKey(passKey, second, info)
		if err != nil {
			return nil, err
		}
		if len(s.Nonce) != aead.NonceSize() {
			return nil, errors.New("the vault's key record is damaged")
		}
		key, err := aead.Open(dst[:0], s.Nonce, s.Wrapped, chipContext(b, name, context))
		if err != nil {
			return nil, wrong
		}
		return key, nil
	}
	if c.recovery != nil {
		return open(b.Recovery, c.recovery, infoRecoveryWrap, "recovery", ErrWrongRecovery)
	}

	auth, err := chipAuth(passKey)
	if err != nil {
		return nil, err
	}
	defer clear(auth)
	chip, err := c.ask()
	if err != nil {
		return nil, err
	}
	machine, err := chip.Unseal(b.Parent, b.Public, b.Private, auth)
	chip.Close()
	switch {
	case errors.Is(err, tpm.ErrAuth):
		return nil, ErrWrongKey
	case errors.Is(err, tpm.ErrOtherChip):
		return nil, fmt.Errorf("%w (%v)", ErrOtherChip, err)
	case err != nil:
		return nil, fmt.Errorf("%w, and that chip did not do its part: %v", ErrNoChip, err)
	}
	defer clear(machine)
	return open(&b.Chip, machine, infoChipWrap, "chip", ErrWrongKey)
}

// HasRecovery reports whether a key record of KindChip holds a slot for a
// recovery key.
func HasRecovery(wrapped []byte) bool {
	b, err := parseChip(wrapped)
	return err == nil && b.Recovery != nil
}

// The recovery key as a person writes it down: 32 characters for the key
// and 4 to catch a typing mistake, in groups of four. The alphabet has no
// I, L, O or U; a typed I or L is read as 1 and an O as 0.
const recoveryAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var recoveryText = base32.NewEncoding(recoveryAlphabet).WithPadding(base32.NoPadding)

// recoveryCheck is not a protection, only a spell check: 20 bits that
// depend on every character of the key.
func recoveryCheck(key []byte) [4]byte {
	h := sha256.New()
	h.Write([]byte("claimtag recovery key check\x00"))
	h.Write(key)
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	v := uint32(sum[0])<<12 | uint32(sum[1])<<4 | uint32(sum[2])>>4
	var out [4]byte
	for i := range out {
		out[i] = recoveryAlphabet[(v>>(15-5*i))&31]
	}
	return out
}

// FormatRecovery writes a recovery key the way it is shown to the owner. It
// goes through no string: the caller wipes what it gets.
func FormatRecovery(key []byte) []byte {
	n := recoveryText.EncodedLen(len(key))
	plain := make([]byte, n, n+4)
	defer func() { clear(plain[:cap(plain)]) }()
	recoveryText.Encode(plain, key)
	check := recoveryCheck(key)
	plain = append(plain, check[:]...)
	out := make([]byte, 0, len(plain)+len(plain)/4)
	for i := 0; i < len(plain); i += 4 {
		if i > 0 {
			out = append(out, '-')
		}
		out = append(out, plain[i:min(i+4, len(plain))]...)
	}
	return out
}

// ErrRecoveryTyped means that what was typed is not a recovery key: it has
// the wrong length, a character that no key has, or a typing mistake.
var ErrRecoveryTyped = errors.New("that is not a recovery key: a recovery key has 36 letters and digits, and here one is missing or typed wrong")

// ParseRecovery reads a recovery key as a person types it: in any case,
// with or without the dashes and spaces.
func ParseRecovery(text []byte) ([]byte, error) {
	clean := make([]byte, 0, 36)
	defer func() { clear(clean[:cap(clean)]) }()
	for _, c := range text {
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		gap := c == '-' || c == ' ' || c == '\t' || c == '\r' || c == '\n'
		if len(clean) == cap(clean) && !gap {
			return nil, ErrRecoveryTyped // too long
		}
		switch {
		case gap:
		case c == 'O':
			clean = append(clean, '0')
		case c == 'I' || c == 'L':
			clean = append(clean, '1')
		case strings.IndexByte(recoveryAlphabet, c) >= 0:
			clean = append(clean, c)
		default:
			return nil, ErrRecoveryTyped
		}
	}
	if len(clean) != 36 {
		return nil, ErrRecoveryTyped
	}
	key := make([]byte, RecoveryLen)
	n, err := recoveryText.Decode(key, clean[:32])
	if err != nil || n != RecoveryLen || recoveryCheck(key) != [4]byte(clean[32:36]) {
		clear(key)
		return nil, ErrRecoveryTyped
	}
	return key, nil
}
