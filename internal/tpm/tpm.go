// Package tpm talks to a TPM 2.0 security chip: just enough to hand it a
// small secret to keep, and to get the secret back.
//
// It builds and reads the chip's commands as the TPM 2.0 Library
// specification (part 3, "Commands") lays them out. It holds no cryptography
// of its own. Commands are authorized with a plain password authorization,
// which needs none; the price is that what travels between this program and
// the chip is not encrypted (see docs/CRYPTO.md).
//
// What it sends, and nothing else:
//
//	TPM2_GetCapability   read a few properties of the chip
//	TPM2_CreatePrimary   rebuild the parent key from the chip's own seed
//	TPM2_Create          make a sealed object that holds the secret
//	TPM2_Load            load that object again
//	TPM2_Unseal          read the secret out of it
//	TPM2_FlushContext    drop what was loaded
//
// Nothing is stored in the chip, no counter of the chip is changed, and its
// lock against guessing is never touched: the sealed object is made with the
// attribute noDA.
package tpm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// Errors that callers tell apart.
var (
	// ErrAuth means the chip refused the authorization of a sealed object:
	// the passphrase it was derived from is wrong.
	ErrAuth = errors.New("the security chip refused the authorization")
	// ErrOtherChip means the chip does not accept the sealed object: it was
	// made by another chip, the chip was reset since, or it is damaged.
	ErrOtherChip = errors.New("the security chip does not accept this vault's key record: it was made on another machine, the chip was reset since, or the record is damaged")
	// ErrOwnerPassword means the chip's storage hierarchy has a password.
	ErrOwnerPassword = errors.New("the security chip's owner password is set, and claimtag does not ask for it: this chip cannot be used")
	// ErrDisabled means the chip's storage hierarchy is switched off.
	ErrDisabled = errors.New("the security chip's storage is switched off in the firmware settings")
)

// Error is an answer of the chip that says no.
type Error struct {
	Command string
	Code    uint32
}

func (e *Error) Error() string {
	return fmt.Sprintf("the security chip refused %s (code 0x%03x, %s)", e.Command, e.Code, codeName(e.Code))
}

// Transport carries one command to the chip and brings its answer back.
type Transport interface {
	Send(command []byte) (response []byte, err error)
	Close() error
}

// Chip is an open connection to a security chip.
type Chip struct {
	t Transport
}

// New returns a Chip that talks through t.
func New(t Transport) *Chip { return &Chip{t: t} }

// Close ends the connection. With the kernel's device, everything that was
// loaded through it is dropped as well.
func (c *Chip) Close() error { return c.t.Close() }

// Values of the specification that are used here.
const (
	tagNoSessions = 0x8001
	tagSessions   = 0x8002

	ccCreatePrimary = 0x00000131
	ccCreate        = 0x00000153
	ccLoad          = 0x00000157
	ccUnseal        = 0x0000015E
	ccFlushContext  = 0x00000165
	ccGetCapability = 0x0000017A

	rhOwner    = 0x40000001
	rsPassword = 0x40000009

	algKeyedHash = 0x0008
	algSHA256    = 0x000B
	algNull      = 0x0010
	algAES       = 0x0006
	algCFB       = 0x0043
	algECC       = 0x0023
	curveP256    = 0x0003

	capProperties = 0x00000006
	ptFamily      = 0x00000100
	ptManufact    = 0x00000105
	ptPermanent   = 0x00000200
	ptStartup     = 0x00000201
	ptLockoutCnt  = 0x0000020E

	// Object attributes.
	attrFixedTPM     = 1 << 1
	attrFixedParent  = 1 << 4
	attrDataOrigin   = 1 << 5
	attrUserWithAuth = 1 << 6
	attrNoDA         = 1 << 10
	attrRestricted   = 1 << 16
	attrDecrypt      = 1 << 17

	rcSuccess  = 0
	rcFmt1     = 0x080
	rcWarn     = 0x900
	rcRetry    = rcWarn + 0x022
	rcYielded  = rcWarn + 0x008
	rcTesting  = rcWarn + 0x00A
	rcAuthFail = 0x00E // format 1
	rcBadAuth  = 0x022 // format 1
	rcIntegr   = 0x01F // format 1
	rcHierarch = 0x005 // format 1

	// MaxSecret is the most a sealed object holds here. The chip's own limit
	// is 128 bytes.
	MaxSecret = 64
	// MaxAuth is the longest authorization of an object whose name is a
	// SHA-256 digest.
	MaxAuth = 32

	maxResponse = 8192
)

// ParentV1 names the parent key that sealed objects are made under: an ECC
// P-256 storage key of the owner hierarchy with the attributes of the usual
// storage root key and an empty point. The chip derives it from its own seed,
// so the same chip gives the same key every time and nothing is stored in
// the chip. A vault's key record says which parent it was made under; this
// one must never change.
const ParentV1 = "owner-ecc-p256-v1"

// A writer for the chip's big-endian structures.
type wr struct{ b []byte }

func (w *wr) u8(v uint8)   { w.b = append(w.b, v) }
func (w *wr) u16(v uint16) { w.b = binary.BigEndian.AppendUint16(w.b, v) }
func (w *wr) u32(v uint32) { w.b = binary.BigEndian.AppendUint32(w.b, v) }

// sized appends p with its length in front (the specification's TPM2B).
func (w *wr) sized(p []byte) {
	w.u16(uint16(len(p)))
	w.b = append(w.b, p...)
}

// A reader that remembers the first thing that went wrong, so that a short
// or damaged answer cannot make it read past the end.
type rd struct {
	b   []byte
	bad bool
}

func (r *rd) take(n int) []byte {
	if r.bad || n < 0 || n > len(r.b) {
		r.bad = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *rd) u8() uint8 {
	if p := r.take(1); p != nil {
		return p[0]
	}
	return 0
}

func (r *rd) u16() uint16 {
	if p := r.take(2); p != nil {
		return binary.BigEndian.Uint16(p)
	}
	return 0
}

func (r *rd) u32() uint32 {
	if p := r.take(4); p != nil {
		return binary.BigEndian.Uint32(p)
	}
	return 0
}

func (r *rd) sized() []byte { return r.take(int(r.u16())) }

// command builds one command. auths holds one password per handle that
// needs an authorization; with none the command has no authorization area.
func command(code uint32, handles []uint32, auths [][]byte, params []byte) []byte {
	// Room for all of it at once: a slice that grows leaves its earlier
	// content behind in memory, and that content can be an authorization.
	size := 10 + 4*len(handles) + len(params)
	areaSize := 0
	for _, a := range auths {
		areaSize += 4 + 2 + 1 + 2 + len(a)
	}
	if auths != nil {
		size += 4 + areaSize
	}
	w := &wr{b: make([]byte, 0, size)}
	tag := uint16(tagNoSessions)
	if auths != nil {
		tag = tagSessions
	}
	w.u16(tag)
	w.u32(0) // the size, set below
	w.u32(code)
	for _, h := range handles {
		w.u32(h)
	}
	if auths != nil {
		area := &wr{b: make([]byte, 0, areaSize)}
		for _, a := range auths {
			area.u32(rsPassword)
			area.sized(nil) // no nonce
			area.u8(0)      // no session attributes
			area.sized(a)
		}
		w.u32(uint32(len(area.b)))
		w.b = append(w.b, area.b...)
		clear(area.b)
	}
	w.b = append(w.b, params...)
	binary.BigEndian.PutUint32(w.b[2:], uint32(len(w.b)))
	return w.b
}

// run sends one command and returns what follows the answer's header. A
// chip that is busy is asked again a few times.
func (c *Chip) run(name string, cmd []byte) ([]byte, error) {
	defer clear(cmd)
	for try := 0; ; try++ {
		resp, err := c.t.Send(cmd)
		if err != nil {
			return nil, fmt.Errorf("the security chip did not answer %s: %w", name, err)
		}
		r := &rd{b: resp}
		tag, size, code := r.u16(), r.u32(), r.u32()
		if r.bad || int(size) != len(resp) || (tag != tagNoSessions && tag != tagSessions) {
			clear(resp)
			return nil, fmt.Errorf("the security chip's answer to %s cannot be read", name)
		}
		if code == rcSuccess {
			return r.b, nil
		}
		clear(resp)
		if (code == rcRetry || code == rcYielded || code == rcTesting) && try < 20 {
			time.Sleep(time.Duration(50*(try+1)) * time.Millisecond)
			continue
		}
		return nil, &Error{Command: name, Code: code}
	}
}

// fmt1 returns the error number of a format-one code, or -1.
func fmt1(code uint32) int {
	if code&rcFmt1 == 0 {
		return -1
	}
	return int(code & 0x3F)
}

func isCode(err error, number int) bool {
	var e *Error
	return errors.As(err, &e) && fmt1(e.Code) == number
}

// Info is what the chip says about itself.
type Info struct {
	Manufacturer   string // four characters, for example "IFX"
	Family         string // "2.0"
	OwnerPassword  bool   // the storage hierarchy needs a password
	StorageEnabled bool
	InLockout      bool   // too many wrong guesses were made at some object
	FailedTries    uint32 // the chip's counter of wrong guesses
}

func (c *Chip) properties(first, count uint32) (map[uint32]uint32, error) {
	w := &wr{}
	w.u32(capProperties)
	w.u32(first)
	w.u32(count)
	body, err := c.run("TPM2_GetCapability", command(ccGetCapability, nil, nil, w.b))
	if err != nil {
		return nil, err
	}
	r := &rd{b: body}
	r.u8() // more data
	if r.u32() != capProperties {
		return nil, errors.New("the security chip's answer to TPM2_GetCapability cannot be read")
	}
	n := r.u32()
	out := map[uint32]uint32{}
	for i := uint32(0); i < n && !r.bad; i++ {
		k, v := r.u32(), r.u32()
		out[k] = v
	}
	if r.bad {
		return nil, errors.New("the security chip's answer to TPM2_GetCapability is cut short")
	}
	return out, nil
}

func fourChars(v uint32) string {
	var b []byte
	for _, c := range []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)} {
		if c > 0x20 && c < 0x7f {
			b = append(b, c)
		}
	}
	return string(b)
}

// Info reads the chip's properties. It changes nothing.
func (c *Chip) Info() (Info, error) {
	fixed, err := c.properties(ptFamily, 8)
	if err != nil {
		return Info{}, err
	}
	vars, err := c.properties(ptPermanent, 16)
	if err != nil {
		return Info{}, err
	}
	return Info{
		Manufacturer:   fourChars(fixed[ptManufact]),
		Family:         fourChars(fixed[ptFamily]),
		OwnerPassword:  vars[ptPermanent]&1 != 0,
		InLockout:      vars[ptPermanent]&(1<<9) != 0,
		StorageEnabled: vars[ptStartup]&(1<<1) != 0,
		FailedTries:    vars[ptLockoutCnt],
	}, nil
}

// parentPublic is the public area that ParentV1 stands for.
func parentPublic() []byte {
	w := &wr{}
	w.u16(algECC)
	w.u16(algSHA256)
	w.u32(attrFixedTPM | attrFixedParent | attrDataOrigin | attrUserWithAuth | attrNoDA | attrRestricted | attrDecrypt)
	w.sized(nil) // no policy
	w.u16(algAES)
	w.u16(128)
	w.u16(algCFB)
	w.u16(algNull) // no signing scheme
	w.u16(curveP256)
	w.u16(algNull) // no key derivation
	w.sized(nil)   // the point: empty
	w.sized(nil)
	return w.b
}

// sealedPublic is the public area of a sealed object: a keyed-hash object
// that neither signs nor decrypts, tied to this chip and this parent, opened
// by its authorization, and outside the chip's lock against guessing.
func sealedPublic() []byte {
	w := &wr{}
	w.u16(algKeyedHash)
	w.u16(algSHA256)
	w.u32(attrFixedTPM | attrFixedParent | attrUserWithAuth | attrNoDA)
	w.sized(nil)   // no policy
	w.u16(algNull) // no scheme: it only holds data
	w.sized(nil)   // nothing unique yet
	return w.b
}

// creation is the part that TPM2_CreatePrimary and TPM2_Create share.
func creation(auth, data, public []byte) []byte {
	// Sized exactly, for the reason given in command.
	sens := &wr{b: make([]byte, 0, 4+len(auth)+len(data))}
	sens.sized(auth)
	sens.sized(data)
	w := &wr{b: make([]byte, 0, 2+len(sens.b)+2+len(public)+2+4)}
	w.sized(sens.b)
	clear(sens.b)
	w.sized(public)
	w.sized(nil) // no outside information
	w.u32(0)     // no PCR selection
	return w.b
}

// parent rebuilds the parent key and returns its handle.
func (c *Chip) parent(which string) (uint32, error) {
	if which != ParentV1 {
		return 0, fmt.Errorf("this version does not know the parent key %q of the vault's key record", which)
	}
	body, err := c.run("TPM2_CreatePrimary",
		command(ccCreatePrimary, []uint32{rhOwner}, [][]byte{nil}, creation(nil, nil, parentPublic())))
	switch {
	case isCode(err, rcBadAuth), isCode(err, rcAuthFail):
		return 0, ErrOwnerPassword
	case isCode(err, rcHierarch):
		return 0, ErrDisabled
	case err != nil:
		return 0, err
	}
	r := &rd{b: body}
	h := r.u32()
	if r.bad {
		return 0, errors.New("the security chip's answer to TPM2_CreatePrimary is cut short")
	}
	return h, nil
}

func (c *Chip) flush(handle uint32) {
	w := &wr{}
	w.u32(handle)
	c.run("TPM2_FlushContext", command(ccFlushContext, nil, nil, w.b))
}

// TrimAuth removes zero bytes from the end of an authorization. The chip
// does the same with what it stores, so both sides must.
func TrimAuth(auth []byte) []byte {
	for len(auth) > 0 && auth[len(auth)-1] == 0 {
		auth = auth[:len(auth)-1]
	}
	return auth
}

// Seal hands secret to the chip and returns the sealed object that holds
// it, in two parts. Only this chip can load them, and it gives the secret
// only to who knows auth. The two parts are not secret.
func (c *Chip) Seal(secret, auth []byte) (public, private []byte, err error) {
	if len(secret) == 0 || len(secret) > MaxSecret {
		return nil, nil, fmt.Errorf("a sealed secret must have 1 to %d bytes", MaxSecret)
	}
	if auth = TrimAuth(auth); len(auth) == 0 || len(auth) > MaxAuth {
		return nil, nil, fmt.Errorf("an authorization must have 1 to %d bytes", MaxAuth)
	}
	p, err := c.parent(ParentV1)
	if err != nil {
		return nil, nil, err
	}
	defer c.flush(p)
	params := creation(auth, secret, sealedPublic())
	body, err := c.run("TPM2_Create", command(ccCreate, []uint32{p}, [][]byte{nil}, params))
	clear(params)
	if err != nil {
		return nil, nil, err
	}
	r := &rd{b: body}
	r.u32() // the size of the parameters
	private = append([]byte(nil), r.sized()...)
	public = append([]byte(nil), r.sized()...)
	if r.bad || len(private) == 0 || len(public) == 0 {
		return nil, nil, errors.New("the security chip's answer to TPM2_Create is cut short")
	}
	return public, private, nil
}

// Unseal loads a sealed object and returns its secret. The caller wipes it.
func (c *Chip) Unseal(parent string, public, private, auth []byte) ([]byte, error) {
	if auth = TrimAuth(auth); len(auth) == 0 || len(auth) > MaxAuth {
		return nil, fmt.Errorf("an authorization must have 1 to %d bytes", MaxAuth)
	}
	p, err := c.parent(parent)
	if err != nil {
		return nil, err
	}
	defer c.flush(p)
	w := &wr{}
	w.sized(private)
	w.sized(public)
	body, err := c.run("TPM2_Load", command(ccLoad, []uint32{p}, [][]byte{nil}, w.b))
	if err != nil {
		var e *Error
		if errors.As(err, &e) && e.Code&rcFmt1 != 0 {
			// A format-one code names a fault in what was sent: the object
			// is not one that this chip made under this parent.
			return nil, fmt.Errorf("%w (%v)", ErrOtherChip, err)
		}
		return nil, err
	}
	r := &rd{b: body}
	h := r.u32()
	if r.bad {
		return nil, errors.New("the security chip's answer to TPM2_Load is cut short")
	}
	defer c.flush(h)
	body, err = c.run("TPM2_Unseal", command(ccUnseal, []uint32{h}, [][]byte{auth}, nil))
	switch {
	case isCode(err, rcBadAuth), isCode(err, rcAuthFail):
		return nil, ErrAuth
	case err != nil:
		return nil, err
	}
	r = &rd{b: body}
	r.u32() // the size of the parameters
	secret := append([]byte(nil), r.sized()...)
	clear(body)
	if r.bad || len(secret) == 0 {
		return nil, errors.New("the security chip's answer to TPM2_Unseal is cut short")
	}
	return secret, nil
}

// codeName gives a few response codes their names from the specification.
func codeName(code uint32) string {
	if n := fmt1(code); n >= 0 {
		names := map[int]string{0x01: "ASYMMETRIC", 0x02: "ATTRIBUTES", 0x03: "HASH", 0x04: "VALUE", 0x05: "HIERARCHY",
			0x07: "KEY_SIZE", 0x0A: "TYPE", 0x0B: "HANDLE", 0x0E: "AUTH_FAIL", 0x12: "SCHEME", 0x15: "SIZE",
			0x16: "SYMMETRIC", 0x17: "TAG", 0x1A: "INSUFFICIENT", 0x1F: "INTEGRITY", 0x22: "BAD_AUTH", 0x26: "CURVE"}
		where := ""
		switch n := (code >> 8) & 0xF; {
		case code&0x40 != 0:
			where = fmt.Sprintf(", parameter %d", n)
		case n&8 != 0:
			where = fmt.Sprintf(", authorization %d", n&7)
		case n != 0:
			where = fmt.Sprintf(", handle %d", n)
		}
		if s, ok := names[n]; ok {
			return "TPM_RC_" + s + where
		}
		return "a fault in what was sent" + where
	}
	names := map[uint32]string{0x100: "INITIALIZE", 0x101: "FAILURE", 0x120: "DISABLED", 0x12F: "AUTH_UNAVAILABLE",
		0x130: "REBOOT", 0x142: "COMMAND_SIZE", 0x143: "COMMAND_CODE", 0x144: "AUTHSIZE", 0x902: "OBJECT_MEMORY",
		0x904: "MEMORY", 0x906: "OBJECT_HANDLES", 0x909: "CANCELED", 0x90A: "TESTING", 0x921: "LOCKOUT",
		0x922: "RETRY", 0x923: "NV_UNAVAILABLE"}
	if s, ok := names[code]; ok {
		return "TPM_RC_" + s
	}
	return "see the TPM 2.0 specification, part 2"
}
