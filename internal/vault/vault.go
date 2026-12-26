// Package vault stores the originals, encrypted, in one file.
//
// Names, masks and bindings are kept in clear so that they can be listed while
// the vault is locked. They are authenticated: changing, removing or swapping
// a record makes the next unlock fail. The exact construction is written in
// docs/CRYPTO.md.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"claimtag/internal/keyseal"
	"claimtag/internal/mask"
	"claimtag/internal/secmem"
)

// Format is the version of the vault file layout.
const Format = 1

// Limits on a secret's value.
const (
	MinValueLen = 8
	MaxValueLen = 64 * 1024
)

var (
	ErrLocked    = errors.New("the vault is locked")
	ErrTampered  = errors.New("the vault file was changed outside claimtag, or is damaged")
	ErrNotFound  = errors.New("no secret with that name")
	ErrExists    = errors.New("a secret with that name already exists")
	ErrDuplicate = errors.New("that value is already in the vault under another name")
	ErrIsMask    = errors.New("that value is a claimtag mask, not a secret")
	ErrBadName   = errors.New("a name starts with a letter or underscore and may contain letters, digits, '_', '.' and '-' (64 at most)")
	ErrBadValue  = fmt.Errorf("a value must be between %d and %d bytes long", MinValueLen, MaxValueLen)
)

var nameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

// Binding says where the broker may send an original.
type Binding struct {
	Alias        string   `json:"alias"`
	Scheme       string   `json:"scheme"`
	Host         string   `json:"host"`
	Methods      []string `json:"methods"`
	PathPrefix   string   `json:"path_prefix"`
	Header       string   `json:"header"`
	HeaderScheme string   `json:"header_scheme,omitempty"`
	AllowPrivate bool     `json:"allow_private,omitempty"`
	// For the scheme "postgres" only. Database and User, when set, are the
	// only ones a connection may ask for. TLS is "verify" (the default) or
	// "off", and "off" is accepted only for a loopback address.
	Database string `json:"database,omitempty"`
	User     string `json:"user,omitempty"`
	TLS      string `json:"tls,omitempty"`
}

func (b *Binding) canonical() []byte {
	if b == nil {
		return nil
	}
	private := "0"
	if b.AllowPrivate {
		private = "1"
	}
	out := fields([]byte(b.Alias), []byte(b.Scheme), []byte(b.Host), []byte(strings.Join(b.Methods, ",")),
		[]byte(b.PathPrefix), []byte(b.Header), []byte(b.HeaderScheme), []byte(private))
	if b.Scheme == SchemePostgres {
		// Added after the first format; left out for other schemes so that
		// vault files written before it still verify.
		out = append(out, fields([]byte(b.Database), []byte(b.User), []byte(b.TLS))...)
	}
	return out
}

// Meta is everything about a secret except its value. None of it is secret.
type Meta struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Mask      string   `json:"mask"`
	ShapeMask string   `json:"shape_mask,omitempty"`
	Binding   *Binding `json:"binding,omitempty"`
	Created   string   `json:"created"`
	Updated   string   `json:"updated"`
}

type record struct {
	Meta
	Nonce []byte `json:"nonce"`
	CT    []byte `json:"ct"`
}

type fileData struct {
	Format   int      `json:"format"`
	VaultID  string   `json:"vault_id"`
	SealKind string   `json:"seal_kind"`
	Seal     []byte   `json:"seal"`
	Records  []record `json:"records"`
	MAC      []byte   `json:"mac"`
}

// Vault is an open vault file. It starts locked.
type Vault struct {
	mu     sync.Mutex
	path   string
	f      fileData
	dk     *secmem.Buf // the data key; nil when locked
	macKey *secmem.Buf
	aead   cipher.AEAD
}

// fields joins byte strings so that no two different lists give the same
// result: each part is preceded by its length.
func fields(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = binary.BigEndian.AppendUint64(out, uint64(len(p)))
		out = append(out, p...)
	}
	return out
}

func sealContext(vaultID string) []byte {
	return fields([]byte("claimtag vault v1"), []byte(vaultID))
}

func (v *Vault) recordAAD(m *Meta) []byte {
	return fields([]byte("claimtag record v1"), []byte(v.f.VaultID), []byte(m.ID), []byte(m.Name),
		[]byte(m.Mask), []byte(m.ShapeMask), m.Binding.canonical(), []byte(m.Created), []byte(m.Updated))
}

func (v *Vault) fileMAC() []byte {
	h := hmac.New(sha256.New, v.macKey.Bytes())
	h.Write(fields([]byte("claimtag file v1"), []byte(strconv.Itoa(v.f.Format)), []byte(v.f.VaultID),
		[]byte(v.f.SealKind), v.f.Seal, []byte(strconv.Itoa(len(v.f.Records)))))
	for i := range v.f.Records {
		r := &v.f.Records[i]
		h.Write(fields(v.recordAAD(&r.Meta), r.Nonce, r.CT))
	}
	return h.Sum(nil)
}

// Exists reports whether a vault file is at path.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Create makes a new, empty vault file at path and returns it unlocked.
func Create(path string, sealer keyseal.Sealer) (*Vault, error) {
	if Exists(path) {
		return nil, errors.New("a vault already exists at " + path)
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	dk, err := secmem.New(32)
	if err != nil {
		return nil, err
	}
	if _, err := rand.Read(dk.Bytes()); err != nil {
		dk.Free()
		return nil, err
	}
	v := &Vault{path: path, f: fileData{Format: Format, VaultID: hex.EncodeToString(id), SealKind: sealer.Kind(), Records: []record{}}}
	v.f.Seal, err = sealer.Seal(dk.Bytes(), sealContext(v.f.VaultID))
	if err == nil {
		err = verifySeal(sealer, v.f.Seal, sealContext(v.f.VaultID), dk.Bytes())
	}
	if err != nil {
		dk.Free()
		return nil, err
	}
	if err := v.setKeys(dk); err != nil {
		return nil, err
	}
	if err := v.save(); err != nil {
		v.lock()
		return nil, err
	}
	return v, nil
}

// Load reads the vault file at path. The vault is locked until Unlock.
func Load(path string) (*Vault, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v := &Vault{path: path}
	if err := json.Unmarshal(raw, &v.f); err != nil {
		return nil, fmt.Errorf("the vault file cannot be read: %w", err)
	}
	if v.f.Format != Format {
		return nil, fmt.Errorf("vault file format %d is not supported by this version", v.f.Format)
	}
	return v, nil
}

// setKeys takes ownership of dk and derives the working keys from it.
func (v *Vault) setKeys(dk *secmem.Buf) error {
	encKey, err := hkdf.Key(sha256.New, dk.Bytes(), nil, "claimtag v1 record encryption", 32)
	if err != nil {
		dk.Free()
		return err
	}
	block, err := aes.NewCipher(encKey)
	clear(encKey)
	if err != nil {
		dk.Free()
		return err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		dk.Free()
		return err
	}
	macHeap, err := hkdf.Key(sha256.New, dk.Bytes(), nil, "claimtag v1 file authentication", 32)
	if err != nil {
		dk.Free()
		return err
	}
	macKey, err := secmem.From(macHeap)
	clear(macHeap)
	if err != nil {
		dk.Free()
		return err
	}
	v.dk, v.macKey, v.aead = dk, macKey, aead
	return nil
}

// SealKind says how the vault's data key is wrapped: with the passphrase
// (keyseal.KindPassphrase), or with the passphrase and this machine's
// security chip (keyseal.KindChip).
func (v *Vault) SealKind() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.f.SealKind
}

// HasRecovery reports whether a vault that is bound to a security chip can
// also be opened with a recovery key.
func (v *Vault) HasRecovery() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.f.SealKind == keyseal.KindChip && keyseal.HasRecovery(v.f.Seal)
}

// Rekey gives the vault a new data key, encrypts every secret again under
// it, and wraps the new key with sealer. It is how the passphrase is
// changed and how the vault is bound to a security chip or released from
// it.
//
// A new data key, and not only a new wrapping: a copy of the vault file
// that was made before, together with the old passphrase, then opens
// nothing that this file holds from now on. What that copy held when it was
// made, it still gives away.
//
// The vault must be unlocked. If anything fails, the file and the vault in
// memory stay as they were.
// verifySeal lets a sealer that depends on hardware open what it has just
// sealed, before a vault file is written with it. A seal in software is the
// same computation both ways and needs no such check.
func verifySeal(sealer keyseal.Sealer, wrapped, context, dataKey []byte) error {
	if v, ok := sealer.(interface {
		Verify(wrapped, context, dataKey []byte) error
	}); ok {
		return v.Verify(wrapped, context, dataKey)
	}
	return nil
}

func (v *Vault) Rekey(sealer keyseal.Sealer) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.aead == nil {
		return ErrLocked
	}
	dk, err := secmem.New(32)
	if err != nil {
		return err
	}
	if _, err := rand.Read(dk.Bytes()); err != nil {
		dk.Free()
		return err
	}
	next := &Vault{path: v.path, f: fileData{Format: Format, VaultID: v.f.VaultID, SealKind: sealer.Kind(),
		Records: make([]record, len(v.f.Records))}}
	next.f.Seal, err = sealer.Seal(dk.Bytes(), sealContext(v.f.VaultID))
	if err == nil {
		err = verifySeal(sealer, next.f.Seal, sealContext(v.f.VaultID), dk.Bytes())
	}
	if err != nil {
		dk.Free()
		return err
	}
	if err := next.setKeys(dk); err != nil {
		return err
	}
	for i := range v.f.Records {
		buf, pt, err := v.open(&v.f.Records[i])
		if err != nil {
			next.lock()
			return err
		}
		next.f.Records[i] = record{Meta: copyMeta(v.f.Records[i].Meta)}
		err = next.seal(&next.f.Records[i], pt)
		buf.Free()
		if err != nil {
			next.lock()
			return err
		}
	}
	if err := next.save(); err != nil {
		next.lock()
		return err
	}
	v.lock()
	v.f, v.dk, v.macKey, v.aead = next.f, next.dk, next.macKey, next.aead
	return nil
}

// Unlock opens the vault with sealer and checks that the file is intact.
func (v *Vault) Unlock(sealer keyseal.Sealer) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if sealer.Kind() != v.f.SealKind {
		return fmt.Errorf("this vault is sealed with %q", v.f.SealKind)
	}
	if v.aead != nil {
		// Already open. The passphrase is still looked at: an answer of
		// "yes" to anything would let a guesser start a new count of tries
		// whenever it liked.
		return v.check(sealer)
	}
	dk, err := secmem.New(64)
	if err != nil {
		return err
	}
	key, err := sealer.Unseal(v.f.Seal, sealContext(v.f.VaultID), dk.Bytes()[:0])
	if err != nil {
		dk.Free()
		return err
	}
	if len(key) != 32 {
		dk.Free()
		return ErrTampered
	}
	exact, err := secmem.From(key)
	dk.Free()
	if err != nil {
		return err
	}
	if err := v.setKeys(exact); err != nil {
		return err
	}
	if !hmac.Equal(v.fileMAC(), v.f.MAC) {
		v.lock()
		return ErrTampered
	}
	return nil
}

// Check reports whether sealer opens this vault. It is used to ask for the
// passphrase again before an original is revealed.
// Probe reports whether the sealer opens the vault, and changes nothing:
// a locked vault stays locked.
func (v *Vault) Probe(sealer keyseal.Sealer) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if sealer.Kind() != v.f.SealKind {
		return fmt.Errorf("this vault is sealed with %q", v.f.SealKind)
	}
	if v.aead != nil {
		return v.check(sealer)
	}
	tmp, err := secmem.New(64)
	if err != nil {
		return err
	}
	defer tmp.Free()
	key, err := sealer.Unseal(v.f.Seal, sealContext(v.f.VaultID), tmp.Bytes()[:0])
	if err != nil {
		return err
	}
	if len(key) != 32 {
		return ErrTampered
	}
	return nil
}

func (v *Vault) Check(sealer keyseal.Sealer) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.aead == nil {
		return ErrLocked
	}
	return v.check(sealer)
}

// check is Check for an unlocked vault. The caller holds mu.
func (v *Vault) check(sealer keyseal.Sealer) error {
	tmp, err := secmem.New(64)
	if err != nil {
		return err
	}
	defer tmp.Free()
	key, err := sealer.Unseal(v.f.Seal, sealContext(v.f.VaultID), tmp.Bytes()[:0])
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(key, v.dk.Bytes()) != 1 {
		return keyseal.ErrWrongKey
	}
	return nil
}

// Lock drops the keys from memory.
func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lock()
}

func (v *Vault) lock() {
	v.dk.Free()
	v.macKey.Free()
	v.dk, v.macKey, v.aead = nil, nil, nil
}

// Locked reports whether the vault is locked.
func (v *Vault) Locked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.aead == nil
}

// Count returns the number of secrets.
func (v *Vault) Count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.f.Records)
}

// List returns every secret's metadata, sorted by name. It works while locked;
// in that state the data has not been checked against tampering.
func (v *Vault) List() []Meta {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make([]Meta, len(v.f.Records))
	for i := range v.f.Records {
		out[i] = copyMeta(v.f.Records[i].Meta)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func copyMeta(m Meta) Meta {
	if m.Binding != nil {
		b := *m.Binding
		b.Methods = append([]string(nil), b.Methods...)
		m.Binding = &b
	}
	return m
}

func (v *Vault) find(name string) int {
	for i := range v.f.Records {
		if v.f.Records[i].Name == name {
			return i
		}
	}
	return -1
}

// ByMask returns the secret that a standard or same-shape mask stands for.
func (v *Vault) ByMask(m string) (Meta, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i := range v.f.Records {
		r := &v.f.Records[i]
		if subtle.ConstantTimeCompare([]byte(r.Mask), []byte(m)) == 1 ||
			(r.ShapeMask != "" && subtle.ConstantTimeCompare([]byte(r.ShapeMask), []byte(m)) == 1) {
			return copyMeta(r.Meta), true
		}
	}
	return Meta{}, false
}

// open decrypts a record into locked memory. The caller frees the buffer.
func (v *Vault) open(r *record) (*secmem.Buf, []byte, error) {
	buf, err := secmem.New(len(r.CT))
	if err != nil {
		return nil, nil, err
	}
	pt, err := v.aead.Open(buf.Bytes()[:0], r.Nonce, r.CT, v.recordAAD(&r.Meta))
	if err != nil {
		buf.Free()
		return nil, nil, ErrTampered
	}
	return buf, pt, nil
}

func (v *Vault) seal(r *record, value []byte) error {
	r.Nonce = make([]byte, v.aead.NonceSize())
	if _, err := rand.Read(r.Nonce); err != nil {
		return err
	}
	r.CT = v.aead.Seal(nil, r.Nonce, value, v.recordAAD(&r.Meta))
	return nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Add stores a new secret and returns its metadata. shapeKeep < 0 makes only
// a standard mask; otherwise a same-shape mask is made as well, keeping the
// first shapeKeep bytes (see mask.Shape). The caller wipes value.
func (v *Vault) Add(name string, value []byte, shapeKeep int) (Meta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.aead == nil {
		return Meta{}, ErrLocked
	}
	if !nameRE.MatchString(name) {
		return Meta{}, ErrBadName
	}
	if len(value) < MinValueLen || len(value) > MaxValueLen {
		return Meta{}, ErrBadValue
	}
	if mask.IsStandard(string(value)) {
		return Meta{}, ErrIsMask
	}
	if v.find(name) >= 0 {
		return Meta{}, ErrExists
	}
	for i := range v.f.Records {
		r := &v.f.Records[i]
		if subtle.ConstantTimeCompare([]byte(r.ShapeMask), value) == 1 && r.ShapeMask != "" {
			return Meta{}, ErrIsMask
		}
		buf, pt, err := v.open(r)
		if err != nil {
			return Meta{}, err
		}
		same := subtle.ConstantTimeCompare(pt, value) == 1
		buf.Free()
		if same {
			return Meta{}, fmt.Errorf("%w (%s)", ErrDuplicate, r.Name)
		}
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return Meta{}, err
	}
	r := record{Meta: Meta{ID: hex.EncodeToString(id), Name: name, Created: now()}}
	r.Updated = r.Created
	for {
		m, err := mask.New()
		if err != nil {
			return Meta{}, err
		}
		if !v.maskTaken(m) {
			r.Mask = m
			break
		}
	}
	if shapeKeep >= 0 {
		for {
			m, err := mask.Shape(value, shapeKeep)
			if err != nil {
				return Meta{}, err
			}
			if !v.maskTaken(m) {
				r.ShapeMask = m
				break
			}
		}
	}
	if err := v.seal(&r, value); err != nil {
		return Meta{}, err
	}
	v.f.Records = append(v.f.Records, r)
	if err := v.save(); err != nil {
		v.f.Records = v.f.Records[:len(v.f.Records)-1]
		return Meta{}, err
	}
	return copyMeta(r.Meta), nil
}

func (v *Vault) maskTaken(m string) bool {
	for i := range v.f.Records {
		if v.f.Records[i].Mask == m || v.f.Records[i].ShapeMask == m {
			return true
		}
	}
	return false
}

// Remove deletes a secret.
func (v *Vault) Remove(name string) (Meta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.aead == nil {
		return Meta{}, ErrLocked
	}
	i := v.find(name)
	if i < 0 {
		return Meta{}, ErrNotFound
	}
	old := append([]record(nil), v.f.Records...)
	m := v.f.Records[i].Meta
	v.f.Records = append(v.f.Records[:i], v.f.Records[i+1:]...)
	if err := v.save(); err != nil {
		v.f.Records = old
		return Meta{}, err
	}
	return copyMeta(m), nil
}

// SetBinding sets or clears (nil) the binding of a secret.
func (v *Vault) SetBinding(name string, b *Binding) (Meta, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.aead == nil {
		return Meta{}, ErrLocked
	}
	i := v.find(name)
	if i < 0 {
		return Meta{}, ErrNotFound
	}
	if b != nil {
		for j := range v.f.Records {
			if j != i && v.f.Records[j].Binding != nil && v.f.Records[j].Binding.Alias == b.Alias {
				return Meta{}, fmt.Errorf("the alias %q is already used by %s", b.Alias, v.f.Records[j].Name)
			}
		}
	}
	old := v.f.Records[i]
	buf, pt, err := v.open(&old)
	if err != nil {
		return Meta{}, err
	}
	defer buf.Free()
	r := old
	if b != nil {
		c := *b
		c.Methods = append([]string(nil), b.Methods...)
		r.Binding = &c
	} else {
		r.Binding = nil
	}
	r.Updated = now()
	if err := v.seal(&r, pt); err != nil {
		return Meta{}, err
	}
	v.f.Records[i] = r
	if err := v.save(); err != nil {
		v.f.Records[i] = old
		return Meta{}, err
	}
	return copyMeta(r.Meta), nil
}

// WithValue calls fn with the original of the named secret. The slice lives in
// locked memory and is wiped when fn returns; fn must not keep it.
func (v *Vault) WithValue(name string, fn func(Meta, []byte) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.aead == nil {
		return ErrLocked
	}
	i := v.find(name)
	if i < 0 {
		return ErrNotFound
	}
	buf, pt, err := v.open(&v.f.Records[i])
	if err != nil {
		return err
	}
	defer buf.Free()
	return fn(copyMeta(v.f.Records[i].Meta), pt)
}

// Each calls fn for every secret, with the same rules as WithValue.
func (v *Vault) Each(fn func(Meta, []byte) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.aead == nil {
		return ErrLocked
	}
	for i := range v.f.Records {
		buf, pt, err := v.open(&v.f.Records[i])
		if err != nil {
			return err
		}
		err = fn(copyMeta(v.f.Records[i].Meta), pt)
		buf.Free()
		if err != nil {
			return err
		}
	}
	return nil
}

// save writes the file atomically: a new file in the same folder, synced,
// then renamed over the old one. No backup copy is kept.
func (v *Vault) save() error {
	v.f.MAC = v.fileMAC()
	raw, err := json.MarshalIndent(&v.f, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(v.path)
	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, v.path); err != nil {
		os.Remove(name)
		return err
	}
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}
